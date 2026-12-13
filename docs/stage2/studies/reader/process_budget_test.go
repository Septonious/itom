package imap

import (
	"context"
	"crypto/sha256"
	"os"
	"reflect"
	"testing"
	"time"

	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

// The parent owns admission, reservations and the fault fixture. Each
// child owns four TLS roles. No inter-process timestamp is subtracted.
type processLane struct {
	r            *sharedBudgetRun
	d            *jointDevice
	slot         retention.Slot
	writer       *conductor.Writer
	source, sink *budgetEndpoint
}

func (l *processLane) setup(t *testing.T, owner conductor.AccountOwner, n int) {
	t.Helper()
	cursor := l.sink.cursor
	l.slot = retention.Slot{Folder: cursor.Mailbox, Validity: cursor.Validity, Generation: uint64(n + 1), Session: "fixture", Direction: [2]string{"up", "down"}[n%2]}
	l.r.slots[n] = l.slot
	d := l.d
	var err error
	l.writer, err = d.flight.BindAccountWriter(owner, d.direction, time.Since(d.clock))
	assertProcessOK(t, err)
	if l.writer.SetReady(true, time.Since(d.clock)) != conductor.ErrWriter {
		t.Fatal("unverified writer ready")
	}
	ledger := l.r.store.Ledger()
	assertProcessOK(t, ledger.Open(l.slot))
	id, err := ledger.Reserve(l.slot, l.r.literal, false)
	assertProcessOK(t, err)
	tag := l.source.call(t, "setup").Ref
	received := l.sink.call(t, "read").Ref
	if tag != received || received.Mailbox != cursor.Mailbox || received.Validity != cursor.Validity || received.UID == 0 {
		t.Fatal("bad setup")
	}
	l.sink.cursor = received
	assertProcessOK(t, ledger.Receive(l.slot, id, uint32(received.UID)))
	assertProcessOK(t, ledger.Confirm(l.slot, id, uint32(tag.UID)))
}

type processWrite struct {
	ticket                    conductor.Ticket
	id                        uint64
	hold                      *feedbackWrite
	start, submitted, visible time.Time
	reserve                   time.Duration
}

// One decision owner. A negative check must leave no occupied writer.
// A positive check never replaces the authoritative durable reservation.
func (l *processLane) begin(t *testing.T, ctx context.Context) (*processWrite, error) {
	t.Helper()
	r, d := l.r, l.d
	ledger := r.store.Ledger()
	w := &processWrite{start: time.Now()}
	for {
		if err := ledger.CheckReserve(l.slot, r.literal, false); err != nil {
			return nil, err
		}
		at := time.Since(d.clock)
		ticket, retry, err := d.flight.BeginAvailable(1, d.direction, 0, feedbackUnit, at)
		if err == conductor.ErrBusy && retry > at {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(time.Until(d.clock.Add(retry))):
			}
			continue
		}
		assertProcessOK(t, err)
		w.ticket = ticket
		start := time.Now()
		w.id, err = ledger.Reserve(l.slot, r.literal, false)
		w.reserve = time.Since(start)
		assertProcessOK(t, err)
		break
	}
	w.hold = &feedbackWrite{visible: make(chan struct{}), respond: make(chan bool, 1)}
	if !r.path.armed.CompareAndSwap(nil, w.hold) {
		t.Fatal("unexpected overlap")
	}
	w.submitted = time.Now()
	l.source.call(t, "begin")
	select {
	case <-w.hold.visible:
		w.visible = time.Now()
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return w, nil
}

func (l *processLane) verify(t *testing.T, w *processWrite) {
	t.Helper()
	before := time.Now()
	result := l.sink.call(t, "read")
	end := time.Now()
	ref, cursor := result.Ref, l.sink.cursor
	if ref.Mailbox != cursor.Mailbox || ref.Validity != cursor.Validity || ref.UID <= cursor.UID || result.Service <= 0 || result.Service > end.Sub(before) {
		t.Fatal("bad independent read", result)
	}
	assertProcessOK(t, l.r.store.Ledger().Receive(l.slot, w.id, uint32(ref.UID)))
	l.sink.cursor = ref
	settled := time.Now()
	assertProcessOK(t, l.d.flight.Finish(w.ticket, settled.Sub(l.d.clock), estimate.Measured))
	l.observe(t, w, estimate.ReadCompletion, before, end, false)
	l.observe(t, w, estimate.VerifiedDelivery, w.start, settled, false)
	l.d.verified = append(l.d.verified, settled.Sub(w.start))
	t.Logf("SAMPLE gen=%d id=%d visible=%d reserve=%d wait=%d call=%d service=%d persist=%d total=%d", l.slot.Generation, w.id, w.visible.Sub(w.start), w.reserve, before.Sub(w.visible), end.Sub(before), result.Service, settled.Sub(end), settled.Sub(w.start))
}

func (l *processLane) finish(t *testing.T, w *processWrite, hide bool) {
	t.Helper()
	w.hold.respond <- hide
	result := l.source.call(t, "finish")
	completed := time.Now()
	if result.Service <= 0 || result.Service > time.Since(w.start) {
		t.Fatal("command duration")
	}
	t.Logf("COMMAND gen=%d id=%d hidden=%t service=%d", l.slot.Generation, w.id, result.Uncertain, result.Service)
	if hide {
		if !result.Uncertain || result.Ref != (Reference{}) {
			t.Fatal("expected uncertain tag")
		}
	} else {
		if result.Uncertain || result.Ref != l.sink.cursor {
			t.Fatal("wrong tag")
		}
		assertProcessOK(t, l.r.store.Ledger().Confirm(l.slot, w.id, uint32(result.Ref.UID)))
	}
	l.observe(t, w, estimate.AppendCompletion, w.submitted, completed, hide)
	d := l.d
	assertProcessOK(t, d.flight.WriterDone(w.ticket, !hide, time.Since(d.clock)))
	if d.flight.Finish(w.ticket, time.Since(d.clock), estimate.Ambiguous) != conductor.ErrTicket {
		t.Fatal("receipt overwritten")
	}
}

func processCycle(t *testing.T, ctx context.Context, r *sharedBudgetRun, fixture processFixture, round int, early bool, old conductor.AccountOwner) conductor.AccountOwner {
	t.Helper()
	p := r.devices[0].profile
	owner, err := p.Reserve(p.Revision(), 0, 0)
	assertProcessOK(t, err)
	a := launchEndpoint(t, ctx, budgetSetup{fixture, round, 0})
	b := launchEndpoint(t, ctx, budgetSetup{fixture, round, 1})
	if a.cmd.Process.Pid == b.cmd.Process.Pid {
		t.Fatal("same process")
	}
	up := processLane{r: r, d: &r.devices[0], source: a, sink: b}
	down := processLane{r: r, d: &r.devices[1], source: b, sink: a}
	up.setup(t, owner, 2*round)
	down.setup(t, owner, 2*round+1)
	assertProcessOK(t, p.Verified(owner))
	for _, l := range []*processLane{&up, &down} {
		assertProcessOK(t, l.writer.SetReady(true, time.Since(l.d.clock)))
	}
	before := p.Snapshot()
	if before.Sockets != 4 || before.PerAccount[0] != 4 || before.Usable[0] != 1 {
		t.Fatal("wrong account count")
	}
	if round == 1 && (p.Failed(old) != conductor.ErrRevision || p.Joined(old) != conductor.ErrRevision || p.Snapshot() != before) {
		t.Fatal("stale owner")
	}
	pending, err := up.begin(t, ctx)
	assertProcessOK(t, err)
	if early {
		up.verify(t, pending)
	}
	var last *processWrite
	for index := range 17 {
		last, err = down.begin(t, ctx)
		assertProcessOK(t, err)
		down.verify(t, last)
		if index < 16 {
			down.finish(t, last, false)
		}
	}
	if !early {
		up.verify(t, pending)
	}
	if round == 1 {
		// Leave the reverse writer ready when submitting the over-budget request.
		down.finish(t, last, false)
		ledger := r.store.Ledger()
		prior := ledger.Snapshot()
		extra, err := down.begin(t, ctx)
		if err != retention.ErrCapacity || extra != nil || !reflect.DeepEqual(prior, ledger.Snapshot()) || r.path.commits.Load() != 40 || p.Snapshot().Usable[0] != 1 {
			t.Fatal("invalid denial", err)
		}
		assertProcessOK(t, ledger.CheckReserve(up.slot, r.literal, true))
	}
	up.finish(t, pending, true)
	if p.Snapshot().Usable[0] != 0 || p.Snapshot().Failed[0] != 1 || p.Snapshot().Sockets != 4 {
		t.Fatal("loss released owner")
	}
	if round == 0 {
		if p.DrainReady(owner) || p.Joined(owner) != conductor.ErrBusy {
			t.Fatal("joined with reverse command outstanding")
		}
		down.finish(t, last, false)
	}
	if !p.DrainReady(owner) {
		t.Fatal("command remained charged")
	}
	checkProcessTiming(t, r, round)
	for _, e := range []*budgetEndpoint{a, b} {
		e.call(t, "close")
	}
	for _, e := range []*budgetEndpoint{a, b} {
		e.join(t)
	}
	assertProcessOK(t, p.Joined(owner))
	if p.Snapshot().Sockets != 0 || p.Joined(owner) != conductor.ErrRevision {
		t.Fatal("stale release")
	}
	r.reopen(t)
	snapshot := r.store.Ledger().Snapshot()
	for i, l := range []*processLane{&up, &down} {
		n := round*2 + i
		g := snapshot.Generations[n]
		writes, reads := l.source.log.Writes, l.sink.log.Reads
		if !reconciles(g, writes, reads, n, r.literal) {
			t.Fatal("endpoint log mismatch", n)
		}
		// Challenge the same validator against missing and contradictory
		// evidence without changing either transcript or the live ledger.
		reject := func(badWrites, badReads []endpointEvidence) {
			t.Helper()
			if reconciles(g, badWrites, badReads, n, r.literal) {
				t.Fatal("accepted inconsistent endpoints", n)
			}
		}
		reject(writes, reads[1:])
		bad := append([]endpointEvidence(nil), reads...)
		bad[1] = bad[0]
		reject(writes, bad)
		bad[1] = reads[1]
		bad[1].Digest[0] ^= 1
		reject(writes, bad)
		bad[1] = reads[1]
		bad[1].Ref.Validity++
		reject(writes, bad)
		bad = append([]endpointEvidence(nil), writes...)
		bad[1].Uncertain = !bad[1].Uncertain
		reject(bad, reads)
	}
	// The audit connection exists only after both children have exited.
	audit := fixtureOwner(t, r.config)
	r.inventory(t, audit, round)
	assertProcessOK(t, audit.Close())
	t.Logf("JOIN round=%d records=%d hidden=1 roles=0", round, r.path.commits.Load())
	return owner
}

func TestProcessBudget(t *testing.T) {
	if len(os.Args) == 4 && os.Args[2] == "--" && os.Args[3] == "budget-endpoint" {
		serveEndpoint(t)
		return
	}
	for _, order := range []string{"early", "late"} {
		t.Run(order, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 24*time.Second)
			var r sharedBudgetRun
			defer func() { cancel(); r.close(t) }()
			demand := r.start(t, ctx)
			fixture, peer := localFixtureInfo(t, r.config)
			assertProcessOK(t, peer.Close())
			p := r.devices[0].profile
			old := processCycle(t, ctx, &r, fixture, 0, order == "early", conductor.AccountOwner{})
			if _, err := p.Reserve(p.Revision(), 0, 0); err != conductor.ErrBusy {
				t.Fatal("unapproved retry")
			}
			assertProcessOK(t, p.Reconcile(p.Revision(), demand, conductor.Assignments{1}))
			processCycle(t, ctx, &r, fixture, 1, order == "late", old)
			r.checkDebt(t)
			assertProcessOK(t, p.Detach(p.Revision(), r.devices[0].flight))
			for _, life := range r.endpoints {
				assertProcessOK(t, life.Close(ctx))
			}
			t.Logf("ACCOUNT order=%s records=%d data=%d reserve=%d denied=1", order, r.path.commits.Load(), 40*r.literal, r.literal)
		})
	}
}

// Compare both independent transcripts to the newly opened durable state.
// A hidden command has a reader UID, but must have no sender UID or tag.
func reconciles(g retention.Generation, writes, reads []endpointEvidence, n int, literal uint64) bool {
	count := [2]int{2, 18}[n%2]
	if len(writes) != count || len(reads) != count || len(g.Records) != count || g.Slot.Generation != uint64(n+1) || g.Slot.Folder != budgetFolders[n] {
		return false
	}
	for i, rec := range g.Records {
		in, out := reads[i], writes[i]
		hidden := n%2 == 0 && i == 1
		if in.Uncertain || !rec.Received || in.Ref.Mailbox != g.Slot.Folder || in.Ref.Validity != g.Slot.Validity || uint32(in.Ref.UID) != rec.ReceiptUID || rec.Bytes != literal || rec.Control || in.Digest != out.Digest || in.Digest != sha256.Sum256(budgetMessage(n, i)) {
			return false
		}
		if hidden != out.Uncertain || rec.Terminal == hidden || uint32(out.Ref.UID) != rec.UID {
			return false
		}
		if hidden && out.Ref != (Reference{}) || !hidden && out.Ref != in.Ref {
			return false
		}
	}
	return true
}

// Observe only durations on the parent's monotonic clock. The child's
// service interval is diagnostic and never paired with a parent timestamp.
func (l *processLane) observe(t *testing.T, w *processWrite, kind estimate.Kind, start, end time.Time, ambiguous bool) {
	t.Helper()
	o := estimate.Observation{Generation: 1, Direction: l.d.direction, Sequence: w.id, Kind: kind,
		Phase: estimate.Loaded, LiteralBytes: l.r.literal, At: end.Sub(l.d.clock)}
	if ambiguous {
		o.Outcome = estimate.Ambiguous
	} else {
		o.Duration = end.Sub(start)
	}
	if ok, err := l.d.model.Fold(o); !ok || err != nil {
		t.Fatal("missing timing", o, err)
	}
	if ok, err := l.d.model.Fold(o); ok || err != nil {
		t.Fatal("accepted duplicate timing", o, err)
	}
}

// A missing terminal tag cannot turn a verified arrival into loss or an
// invented zero-duration sample. Include the previous generation on retry.
func checkProcessTiming(t *testing.T, r *sharedBudgetRun, round int) {
	t.Helper()
	up := &r.devices[0]
	m, err := up.model.Model(time.Since(up.clock))
	assertProcessOK(t, err)
	for i := range r.devices {
		d := &r.devices[i]
		want := (round + 1) * [2]int{1, 17}[i]
		stats, err := q.RTT(d.verified)
		assertProcessOK(t, err)
		if stats.Count != want {
			t.Fatal("missing receipt", stats)
		}
		path := m.Timing.Paths[0]
		for _, kind := range []estimate.Kind{estimate.AppendCompletion, estimate.ReadCompletion, estimate.VerifiedDelivery} {
			missing := 0
			if i == 0 && kind == estimate.AppendCompletion {
				missing = want
			}
			dist := path.Measurements[i][kind][estimate.Loaded]
			if dist != path.BySize[i][kind][estimate.ClassifyLiteral(r.literal)][estimate.Loaded] ||
				dist.Count != want-missing || dist.KnownSizes != dist.Count || dist.Ambiguous != missing || dist.Timeouts != 0 {
				t.Fatal("wrong timing population", i, kind, dist)
			}
			if missing != 0 && (dist.State != estimate.Unknown || dist.Max != 0) {
				t.Fatal("timed an uncertain command")
			}
			if kind == estimate.VerifiedDelivery && (dist.Min != stats.Min || dist.Median != stats.Median ||
				dist.P95 != stats.P95 || dist.P99 != stats.P99 || dist.Max != stats.Max) {
				t.Fatal("changed delivery", stats, dist)
			}
		}
	}
}
