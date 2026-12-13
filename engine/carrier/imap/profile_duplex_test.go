package imap

import (
	"context"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// Two devices each hold one account per direction. This deliberately
// exercises concurrent directions without pretending a local TLS server is
// a remote authenticated peer or charging an extra writer on an account.
type duplexDevice [2]jointDevice

func (d *duplexDevice) connect(t *testing.T, ctx context.Context, p *conductor.Profile, id int, clock time.Time) {
	t.Helper()
	up, down := &d[0], &d[1]
	up.attach(t, ctx, p, id, clock, []string{"0", "1", "2", "3", "4"})
	down.device, down.direction = id, estimate.Download
	down.clock, down.life, down.profile, down.flight, down.model = clock, up.life, p, up.flight, up.model
	up.fixtureBase, down.fixtureBase = 10+10*id, 15+10*id
}

func (d *duplexDevice) advance(t *testing.T, at time.Duration, round int) {
	t.Helper()
	tick, err := d[0].flight.Tick(1, at)
	if err != nil || tick.Span > conductor.MaxTick {
		t.Fatal("duplex tick", tick.Span, err)
	}
	for i, v := range tick.Directions {
		j := &d[i]
		if v.VerifiedBytes != feedbackUnit || v.Verified != 1 || v.InFlight != 0 || v.Ambiguous != 0 {
			t.Fatalf("device %d dir %d round %d inconsistent receipt %+v", j.device, i, round, v)
		}
		// A missing counter is not a zero-delivery window. The next
		// observation will span two intervals and must not qualify either.
		if j.device == 1 && i == 1 && round == 0 {
			continue
		}
		ok, err := j.model.FoldCounters(estimate.CounterSample{
			Generation: 1, Direction: j.direction, At: at, Window: v.Limit, Totals: j.totals,
		})
		if err != nil || !ok {
			t.Fatal("duplex counters", err)
		}
	}
}

func TestProfileMailboxDuplex(t *testing.T) {
	if testing.Short() {
		t.Skip("local TLS duplex")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	var devices [2]duplexDevice
	defer func() {
		cancel()
		for i := range devices {
			for j := range devices[i] {
				devices[i][j].workers.Wait()
			}
		}
	}()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var paths [5]feedbackPath
	var cfg [5]TLSConfig
	budget := conductor.ProfileBudget{Count: len(paths), Sockets: 16}
	for i := range paths {
		cfg[i] = paths[i].fixture(t, ctx)
		budget.PerAccount[i] = 4
	}
	p, err := conductor.NewQueuedProfile(budget)
	check(err)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{
		{Generation: 1, Target: 2, Allowed: 0b10111},
		{Generation: 1, Target: 2, Allowed: 0b01111, User: 1},
	}, conductor.Assignments{}))
	clock := time.Now()
	setup := func(j *jointDevice, path int) {
		t.Helper()
		g := reserveGrant(t, p, j.flight, j.life, j.device, path)
		g.direction = j.direction
		paths[path].grant = g
		check(g.openFixture(cfg[path], 1))
		g.verifyGrant(t, p, j.life, j.device, clock)
	}
	active := [4]int{0, 1, 2, 3}
	for i := range devices {
		devices[i].connect(t, ctx, p, i, clock)
		for j := range devices[i] {
			setup(&devices[i][j], active[2*i+j])
		}
	}
	var at time.Duration
	for round := range 3 {
		var writes [4]*feedbackWrite
		for i, path := range active {
			writes[i] = devices[i/2][i%2].begin(t, &paths[path])
		}
		for _, i := range [...]int{1, 2, 0, 3} {
			j, w := &devices[i/2][i%2], writes[i]
			j.read(t, w)
			j.consume(t, w)
			j.respond(t, w, round == 1 && i == 0)
		}
		time.Sleep(time.Until(clock.Add(at + conductor.MinTick)))
		at = time.Since(clock)
		for i := range devices {
			devices[i].advance(t, at, round)
		}
		rev := p.Revision()
		why, err := p.ApplyDemand(rev, devices[1][0].flight, devices[0][0].flight)
		check(err)
		want := [3][2]conductor.TargetReason{
			{conductor.TargetHold, conductor.TargetInsufficient},
			{conductor.TargetPending, conductor.TargetInsufficient},
			{conductor.TargetHold, conductor.TargetHold},
		}
		if why[0] != want[round][0] || why[1] != want[round][1] {
			t.Fatal("unexpected demand", round, why[0], why[1])
		}
		v := p.Snapshot()
		if v.Usable[1] != 12 || v.Demand[0].Target != 2 || v.Demand[1].Target != 2 || v.Sockets != 16 ||
			devices[0][0].life.Status().Owners != 8 || devices[1][0].life.Status().Owners != 8 {
			t.Fatal("wrong owner count or cross-device disruption")
		}
		if round != 1 {
			if v.Revision != rev || v.Usable[0] != 1<<active[0]|2 {
				t.Fatal("unnecessary replan")
			}
			continue
		}
		g := paths[0].grant
		recs := g.ledger.Snapshot().Generations[0].Records
		if len(recs) != 3 || !recs[2].Received || recs[2].Terminal || recs[2].UID != 0 || recs[2].ReceiptUID != uint32(g.cursor.UID) {
			t.Fatal("verified record lost after ambiguous tag")
		}
		if v.Revision != rev+1 || v.Usable[0] != 2 || v.Plan.Granted(0) != 18 || v.Failed[0] != 1 || v.Draining[0] != 1 {
			t.Fatal("failed upgrade", v.Usable[0], v.Plan.Granted(0))
		}
		if _, err = p.Reserve(v.Revision, 0, 4); err != conductor.ErrBusy {
			t.Fatal("uncharged replacement")
		}
		g.close()
		check(p.Joined(g.owner))
		active[0] = 4
		setup(&devices[0][0], 4)
	}
	for i := range devices {
		m, err := devices[i][0].model.Model(at)
		check(err)
		for j := range devices[i] {
			devices[i][j].report(t, 3)
			observed := m.Timing.Paths[0].Measurements[j]
			tags := observed[estimate.AppendCompletion][estimate.Loaded]
			delivered := observed[estimate.VerifiedDelivery][estimate.Loaded]
			missing := 0
			if i == 0 && j == 0 {
				missing = 1
			}
			if delivered.Count != 3 || delivered.Ambiguous != 0 || int(tags.Count) != 3-missing || int(tags.Ambiguous) != missing {
				t.Fatal("command and receipt counts", i, j, tags, delivered)
			}
		}
	}
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}))
	for _, i := range active {
		g := paths[i].grant
		g.close()
		check(p.Joined(g.owner))
	}
	for i, want := range [...]int32{3, 4, 4, 4, 2} {
		if paths[i].commits.Load() != want {
			t.Fatal("lost or repeated publication", i)
		}
	}
	for i := range devices {
		j := &devices[i][0]
		check(j.life.Close(ctx))
		check(p.Detach(p.Revision(), j.flight))
	}
	if p.Snapshot().Sockets != 0 {
		t.Fatal("leaked sockets")
	}
}
