package imap

import (
	"context"
	"errors"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
	"itom.local/engine/session"
)

// A directional stream of a local device. Opposite streams on one device
// share the same flight, estimator, clock and lifecycle. Each keeps its
// own sequence, delivery frontier and worker group.
type jointDevice struct {
	feedbackRun
	device            int
	life              *session.Lifecycle
	direction         estimate.Direction
	ordered, verified []time.Duration
	delivered         time.Duration
}

func (j *jointDevice) attach(t *testing.T, ctx context.Context, p *conductor.Profile, device int, clock time.Time, accounts []string) {
	t.Helper()
	const ceiling = 16 * feedbackUnit
	var err error
	j.device, j.profile, j.clock = device, p, clock
	j.life, err = session.NewLifecycle(ctx, accounts)
	if err != nil {
		t.Fatal(err)
	}
	j.flight, err = p.Attach(p.Revision(), device, 0, conductor.Config{Accounts: len(accounts), Unit: feedbackUnit, Ceiling: ceiling, Target: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	j.model, err = j.flight.EnableDemand(1, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for d := estimate.Upload; d <= estimate.Download; d++ {
		if ok, err := j.model.FoldCounters(estimate.CounterSample{Generation: 1, Direction: d, Window: ceiling}); err != nil || !ok {
			t.Fatal("baseline", err)
		}
	}
	if err := j.flight.TraceDecisions(true); err != nil {
		t.Fatal(err)
	}
}

func (j *jointDevice) window(t *testing.T, at time.Duration, pending uint64) {
	t.Helper()
	tick, err := j.flight.Tick(1, at)
	if err != nil || tick.Span > conductor.MaxTick {
		t.Fatal("joint tick", err, tick.Span)
	}
	for i, v := range tick.Directions {
		s := estimate.CounterSample{Generation: 1, Direction: estimate.Direction(i), At: at, Window: v.Limit, InFlight: v.InFlight}
		if s.Direction == j.direction {
			s.Totals = j.totals
			s.Busy, s.Pending = pending > 0, pending
		} else if v.VerifiedBytes != 0 || v.InFlight != 0 {
			t.Fatal("other direction charged")
		}
		if ok, err := j.model.FoldCounters(s); err != nil || !ok {
			t.Fatal("counter", err)
		}
	}
}

// Consume only a contiguous prefix in application order. Each read verified
// the expected body independently, even when the later body arrived first.
func (j *jointDevice) consume(t *testing.T, writes ...*feedbackWrite) {
	t.Helper()
	for _, w := range writes {
		if w.received <= w.start || w.seq != uint64(len(j.ordered)+1) || w.grant.flight != j.flight {
			t.Fatal("missing, duplicate or foreign body")
		}
		j.delivered = max(j.delivered, w.received)
		j.verified = append(j.verified, w.received-w.start)
		j.ordered = append(j.ordered, j.delivered-w.start)
	}
}

func (j *jointDevice) report(t *testing.T, want int) {
	t.Helper()
	if len(j.ordered) != want || j.seq != uint64(want) || j.totals.DeliveredBytes != uint64(want*feedbackUnit) {
		t.Fatal("lost or duplicated delivery")
	}
	for i, s := range [][]time.Duration{j.verified, j.ordered} {
		dist, err := q.RTT(s)
		if err != nil || dist.Count != want {
			t.Fatal("missing samples", err)
		}
		late := 0
		for _, r := range s {
			if r > 200*time.Millisecond {
				late++
			}
		}
		t.Logf("device=%d direction=%d series=%s attempts=%d lost=0 late=%d times=%+v", j.device, j.direction, [2]string{"verified", "ordered"}[i], want, late, dist)
	}
}

// The fixture deliberately delays two consecutive upload reads while two
// download writers are denied a third grant. Cancel the moving upload after
// its body was verified but before its server returns the APPEND tag.
func TestProfileMailboxJoint(t *testing.T) {
	if testing.Short() {
		t.Skip("joint TLS feedback")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	var devices [2]jointDevice
	defer func() {
		cancel()
		for i := range devices {
			devices[i].workers.Wait()
		}
	}()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var paths [4]feedbackPath
	var cfg [4]TLSConfig
	budget := conductor.ProfileBudget{Count: 4, Sockets: 16}
	for i := range paths {
		cfg[i] = paths[i].fixture(t, ctx)
		budget.PerAccount[i] = 4
	}
	p, err := conductor.NewProfile(budget)
	check(err)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{{Generation: 1, Target: 2, Allowed: 15}, {Generation: 1, User: 1, Target: 2, Allowed: 15}}, conductor.Assignments{}))
	clock := time.Now()
	for i := range devices {
		devices[i].direction = estimate.Direction(i)
		devices[i].attach(t, ctx, p, i, clock, []string{"0", "1", "2", "3"})
	}
	left, right := &devices[0], &devices[1]
	debt := func(n int) {
		t.Helper()
		v := p.Snapshot()
		if v.Sockets != n || left.life.Status().Owners+right.life.Status().Owners != n {
			t.Fatal("lease accounting", n, v.Sockets)
		}
		for i := range devices {
			if v.Starting[i]&v.Usable[i] != 0 || (v.Starting[i]|v.Usable[i])&v.Draining[i] != 0 ||
				(v.Starting[i]|v.Usable[i]|v.Draining[i]).Count()*4 != devices[i].life.Status().Owners {
				t.Fatal("profile and device disagree", i)
			}
		}
	}
	start := func(device, path int) {
		t.Helper()
		j := &devices[device]
		g := reserveGrant(t, p, j.flight, j.life, device, path)
		g.direction = j.direction
		paths[path].grant = g
		check(g.openFixture(cfg[path], 1))
		g.verifyGrant(t, p, j.life, device, clock)
	}
	for i := range paths {
		start(i/2, i)
		debt((i + 1) * 4)
	}
	var last time.Duration
	advance := func(pending uint64, a, b conductor.TargetReason) {
		t.Helper()
		time.Sleep(time.Until(clock.Add(last + conductor.MinTick)))
		last = time.Since(clock)
		left.window(t, last, 0)
		right.window(t, last, pending)
		rev := p.Revision()
		why, err := p.ApplyDemand(rev, right.flight, left.flight)
		check(err)
		if why[0] != a || why[1] != b {
			t.Fatal("unexpected decisions", why[0], why[1], a, b)
		}
		if _, err = p.ApplyDemand(rev, left.flight, right.flight); err == nil {
			t.Fatal("replayed joint decision")
		}
		if a == conductor.TargetReduce && p.Revision() != rev+1 {
			t.Fatal("two target changes require one commit")
		}
	}
	advance(0, conductor.TargetHold, conductor.TargetHold)
	var moving *feedbackWrite
	for round := range 2 {
		slow := left.begin(t, &paths[0])
		if round == 1 {
			moving = left.begin(t, &paths[1])
			left.read(t, moving)
		}
		a, b := right.begin(t, &paths[2]), right.begin(t, &paths[3])
		right.read(t, b)
		right.read(t, a)
		right.consume(t, a, b)
		if b.received >= a.received || right.ordered[len(right.ordered)-1] <= b.received-b.start {
			t.Fatal("missing ordering delay")
		}
		if _, retry, err := right.flight.BeginAvailable(1, estimate.Download, 2, feedbackUnit, time.Since(clock)); err != conductor.ErrBusy || retry != 0 {
			t.Fatal("writer occupancy missing")
		}
		time.Sleep(time.Until(clock.Add(slow.start + 210*time.Millisecond)))
		left.read(t, slow)
		left.consume(t, slow)
		left.respond(t, slow, false)
		if round == 0 {
			advance(3*feedbackUnit, conductor.TargetHold, conductor.TargetHold)
		} else {
			left.consume(t, moving)
			advance(feedbackUnit, conductor.TargetReduce, conductor.TargetExpand)
		}
		right.respond(t, a, false)
		right.respond(t, b, false)
		debt(16)
	}
	v := p.Snapshot()
	g := moving.grant
	if v.Usable[0] != 1 || v.Usable[1] != 12 || v.Draining[0] != 2 || v.Plan.Granted(1) != 14 || p.Joined(g.owner) != conductor.ErrBusy {
		t.Fatal("premature transfer")
	}
	if _, err := p.Reserve(v.Revision, 1, 1); err != conductor.ErrBusy {
		t.Fatal("unsafe replacement")
	}
	g.lease.Stop()
	<-moving.done
	moving.respond <- true
	if !errors.Is(moving.err, ErrAppendUncertain) || !errors.Is(moving.err, context.Canceled) || moving.tag != (Reference{}) {
		t.Fatal("missing ambiguous append", moving.err)
	}
	at := time.Since(clock)
	check(left.flight.WriterDone(moving.ticket, false, at))
	left.observe(t, moving, estimate.AppendCompletion, at, 0, estimate.Ambiguous)
	if left.flight.Finish(moving.ticket, at, estimate.Ambiguous) != conductor.ErrTicket {
		t.Fatal("settled receipt twice")
	}
	recs := g.ledger.Snapshot().Generations[0].Records
	if len(recs) != 2 || !recs[1].Received || recs[1].Terminal || recs[1].UID != 0 || recs[1].ReceiptUID != uint32(g.cursor.UID) {
		t.Fatal("lost uncertain charge")
	}
	tail := func(j *jointDevice, path int) {
		w := j.begin(t, &paths[path])
		j.read(t, w)
		j.consume(t, w)
		j.respond(t, w, false)
	}
	tail(right, 2)
	debt(16)
	g.close()
	check(p.Joined(g.owner))
	debt(12)
	start(1, 1)
	if p.Snapshot().Usable[1] != 14 || p.Failed(g.owner) != conductor.ErrRevision {
		t.Fatal("stale owner or cold replacement")
	}
	debt(16)
	tail(right, 1)
	tail(left, 0)
	left.report(t, 4)
	right.report(t, 6)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}))
	for i, want := range []int32{4, 4, 4, 3} {
		g := paths[i].grant
		g.close()
		check(p.Joined(g.owner))
		if paths[i].commits.Load() != want {
			t.Fatal("unexpected append", i, paths[i].commits.Load())
		}
	}
	debt(0)
	for i := range devices {
		check(devices[i].life.Close(ctx))
		check(p.Detach(p.Revision(), devices[i].flight))
	}
}

// Keep the target at one. Losing the only writer must still make an
// authorized spare selectable. The old owner's four roles consume the
// entire budget until its lease is actually released.
func TestProfileMailboxVacancy(t *testing.T) {
	if testing.Short() {
		t.Skip("local TLS replacement")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	var j jointDevice
	defer func() {
		cancel()
		j.workers.Wait()
	}()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var paths [2]feedbackPath
	cfg := [2]TLSConfig{paths[0].fixture(t, ctx), paths[1].fixture(t, ctx)}
	budget := conductor.ProfileBudget{Count: 2, Sockets: 4}
	budget.PerAccount[0], budget.PerAccount[1] = 4, 4
	p, err := conductor.NewProfile(budget)
	check(err)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{{Generation: 1, Target: 1, Allowed: 3}}, conductor.Assignments{}))
	j.attach(t, ctx, p, 0, time.Now(), []string{"0", "1"})
	g := startGrant(t, p, j.flight, j.life, cfg[0], 0, 0, j.clock)
	paths[0].grant = g
	uncertain := j.begin(t, &paths[0])
	j.respond(t, uncertain, true)
	time.Sleep(time.Until(j.clock.Add(conductor.MinTick)))
	at := time.Since(j.clock)
	j.window(t, at, 0)
	rev := p.Revision()
	why, err := p.ApplyDemand(rev, j.flight)
	check(err)
	v := p.Snapshot()
	if why[0] != conductor.TargetPending || v.Revision != rev+1 || v.Demand[0].Target != 1 || v.Plan.Granted(0) != 2 ||
		v.Failed[0] != 1 || v.Draining[0] != 1 || v.Usable[0] != 0 || v.Sockets != 4 {
		t.Fatal("no replacement plan", why[0], v.Plan.Granted(0))
	}
	if _, err = p.Reserve(v.Revision, 0, 1); err != conductor.ErrBusy {
		t.Fatal("old lease is still charged")
	}
	g.verify(t, session.DataReader, uncertain.record, fixtureText(int(uncertain.seq), feedbackUnit))
	g.close()
	check(p.Joined(g.owner))
	paths[1].grant = startGrant(t, p, j.flight, j.life, cfg[1], 0, 1, j.clock)
	w := j.begin(t, &paths[1])
	j.read(t, w)
	j.respond(t, w, false)
	time.Sleep(time.Until(j.clock.Add(at + conductor.MinTick)))
	j.window(t, time.Since(j.clock), 0)
	rev = p.Revision()
	why, err = p.ApplyDemand(rev, j.flight)
	check(err)
	v = p.Snapshot()
	if why[0] != conductor.TargetHold || v.Revision != rev || v.Failed[0] != 1 || v.Usable[0] != 2 || v.Sockets != 4 ||
		p.Failed(g.owner) != conductor.ErrRevision || j.totals.DeliveredBytes != feedbackUnit {
		t.Fatal("unearned retry, delivery or grant")
	}
	var history [2]conductor.TickSummary
	if n, omitted := j.flight.RecentDecisions(history[:]); n != 2 || omitted != 0 ||
		history[0].Directions[estimate.Upload].Ambiguous != 1 || history[0].Usable != 0 ||
		history[0].Draining != 1 || history[1].Usable != 1 || history[1].Failed != 1 ||
		history[1].Directions[estimate.Upload].VerifiedBytes != feedbackUnit {
		t.Fatal("incorrect failure or recovery observations")
	}
	recs := g.ledger.Snapshot().Generations[0].Records
	if len(recs) != 2 || recs[1].UID != 0 || recs[1].Terminal || !recs[1].Received || recs[1].ReceiptUID != uint32(g.cursor.UID) ||
		paths[0].commits.Load() != 2 || paths[1].commits.Load() != 2 {
		t.Fatal("uncertain publication changed or replayed")
	}
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}))
	paths[1].grant.close()
	check(p.Joined(paths[1].grant.owner))
	check(j.life.Close(ctx))
	check(p.Detach(p.Revision(), j.flight))
	if p.Snapshot().Sockets != 0 || j.life.Status().Owners != 0 {
		t.Fatal("leaked roles")
	}
}
