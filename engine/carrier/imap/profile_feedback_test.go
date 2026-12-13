package imap

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// The fixture controls only the tagged response, after the real local
// mailbox has accepted the literal. All profile and timing updates run
// on the calling scheduler. No field rate is inferred from these holds.
type feedbackWrite struct {
	grant                 *grantFixture
	seq, record           uint64
	ticket                conductor.Ticket
	start, sent, received time.Duration
	message               []byte
	visible               chan struct{}
	respond               chan bool
	done                  chan struct{}
	tag                   Reference
	err                   error
}

type feedbackPath struct {
	grant   *grantFixture
	armed   atomic.Pointer[feedbackWrite]
	commits atomic.Int32
}

func (p *feedbackPath) fixture(t *testing.T, ctx context.Context) TLSConfig {
	cfg, _ := tlsFixtureWithCaps(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &p.commits, func() bool {
			w := p.armed.Swap(nil)
			if w == nil {
				return false
			}
			close(w.visible)
			select {
			case hide := <-w.respond:
				return hide
			case <-ctx.Done():
				return true
			}
		}}
	}, protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}}, "fixture-second")
	cfg.Timeout = 5 * time.Second
	return cfg
}

const (
	feedbackUnit = 1024
	// Five commands are eligible at the start of the first busy interval.
	// The fifth starts after expansion. The last two are offered singly.
	feedbackBurst = 5
)

type feedbackRun struct {
	clock       time.Time
	flight      *conductor.Flight
	profile     *conductor.Profile
	model       *estimate.Estimator
	policy      conductor.DemandControl
	totals      estimate.Counters
	workers     sync.WaitGroup
	fixtureBase int
	seq         uint64
	last        time.Duration
}

func (r *feedbackRun) begin(t *testing.T, p *feedbackPath) *feedbackWrite {
	t.Helper()
	g := p.grant
	r.seq++
	w := &feedbackWrite{grant: g, seq: r.seq, message: fixtureText(r.fixtureBase+int(r.seq), feedbackUnit),
		visible: make(chan struct{}), respond: make(chan bool, 1), done: make(chan struct{})}
	for {
		w.start = time.Since(r.clock)
		ticket, retry, err := r.flight.BeginAvailable(1, g.direction, g.path, feedbackUnit, w.start)
		if err == conductor.ErrBusy && retry > w.start {
			time.Sleep(time.Until(r.clock.Add(retry)))
			continue
		}
		if err != nil || ticket.Path() != g.path {
			t.Fatal("wrong writer", err)
		}
		w.ticket = ticket
		break
	}
	var err error
	w.record, err = g.ledger.Reserve(g.slot, uint64(len(w.message)), false)
	if err != nil || !p.armed.CompareAndSwap(nil, w) {
		t.Fatal("reserve", err)
	}
	ctx := g.lease.Context()
	r.workers.Go(func() {
		defer close(w.done)
		w.sent = time.Since(r.clock)
		w.tag, w.err = g.conn[session.DataWriter].Append(ctx, g.slot.Folder, w.message)
	})
	select {
	case <-w.visible:
	case <-w.done:
		t.Fatal("premature completion", w.err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return w
}

func (r *feedbackRun) observe(t *testing.T, w *feedbackWrite, kind estimate.Kind, at, started time.Duration, result estimate.Outcome) {
	t.Helper()
	o := estimate.Observation{Generation: 1, Direction: w.grant.direction, Sequence: w.seq, At: at,
		Phase: estimate.Loaded, Kind: kind, LiteralBytes: uint64(len(w.message)), Outcome: result}
	if result == estimate.Measured {
		o.Duration = at - started
	}
	if ok, err := r.model.Fold(o); !ok || err != nil {
		t.Fatal("observation", kind, err)
	}
	if ok, err := r.model.Fold(o); ok || err != nil {
		t.Fatal("duplicate observation", kind, err)
	}
}

func (r *feedbackRun) read(t *testing.T, w *feedbackWrite) {
	t.Helper()
	before := time.Since(r.clock)
	w.grant.verify(t, session.DataReader, w.record, fixtureText(r.fixtureBase+int(w.seq), feedbackUnit))
	at := time.Since(r.clock)
	w.received = at
	if err := r.flight.Finish(w.ticket, at, estimate.Measured); err != nil {
		t.Fatal(err)
	}
	r.observe(t, w, estimate.ReadCompletion, at, before, estimate.Measured)
	r.observe(t, w, estimate.VerifiedDelivery, at, w.start, estimate.Measured)
	n := uint64(len(w.message))
	c := estimate.ClassifyLiteral(n)
	r.totals.DeliveredBytes += feedbackUnit
	r.totals.Completed[c]++
	r.totals.CompletedLiteralBytes[c] += n
}

func (r *feedbackRun) respond(t *testing.T, w *feedbackWrite, hide bool) {
	t.Helper()
	w.respond <- hide
	<-w.done
	at := time.Since(r.clock)
	g := w.grant
	if !hide {
		if w.err != nil || w.tag != g.cursor || g.ledger.Confirm(g.slot, w.record, uint32(w.tag.UID)) != nil {
			t.Fatal("confirmation", w.err)
		}
		r.observe(t, w, estimate.AppendCompletion, at, w.sent, estimate.Measured)
		if err := r.flight.WriterDone(w.ticket, true, at); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !errors.Is(w.err, ErrAppendUncertain) || w.tag != (Reference{}) {
		t.Fatal("expected uncertain append", w.err)
	}
	r.observe(t, w, estimate.AppendCompletion, at, 0, estimate.Ambiguous)
	if err := r.flight.WriterDone(w.ticket, false, at); err != nil {
		t.Fatal("uncertain writer", err)
	}
	if w.received != 0 {
		// A verified receipt settled the ticket before the tag was lost.
		// Keep its measurement and never count a second delivery outcome.
		if r.flight.Finish(w.ticket, at, estimate.Ambiguous) != conductor.ErrTicket {
			t.Fatal("replaced verified delivery")
		}
		return
	}
	if r.profile.Joined(g.owner) != conductor.ErrBusy {
		t.Fatal("released unsettled writer")
	}
	if r.flight.Finish(w.ticket, at, estimate.Ambiguous) != nil {
		t.Fatal("uncertain settlement")
	}
	r.observe(t, w, estimate.VerifiedDelivery, at, 0, estimate.Ambiguous)
}

func (r *feedbackRun) tick(t *testing.T, busy bool, want int, reason conductor.TargetReason) {
	t.Helper()
	time.Sleep(time.Until(r.clock.Add(r.last + conductor.MinTick)))
	now := time.Since(r.clock)
	tick, err := r.flight.Tick(1, now)
	if err != nil || tick.Span > conductor.MaxTick {
		t.Fatal("tick", tick.Span, err)
	}
	r.last = now
	for i, v := range tick.Directions {
		s := estimate.CounterSample{Generation: 1, At: now, Direction: estimate.Direction(i), Window: v.Limit, InFlight: v.InFlight}
		if i == int(estimate.Upload) {
			s.Totals = r.totals
			s.Busy = busy
			if busy {
				s.Pending = (feedbackBurst - r.seq) * feedbackUnit
			}
		}
		if ok, err := r.model.FoldCounters(s); !ok || err != nil {
			t.Fatal("counter", err)
		}
	}
	m, err := r.model.Model(now)
	if err != nil {
		t.Fatal(err)
	}
	// The passive input must match the flight on this window. A
	// withheld tag cannot count as an observation of negative delivery.
	up := m.Capacity.Paths[0][estimate.Upload].Observed
	down := m.Capacity.Paths[0][estimate.Download].Observed
	if up.Start != tick.At-tick.Span || up.End != tick.At || up.Busy != busy ||
		up.UsefulBytes != tick.Directions[estimate.Upload].VerifiedBytes ||
		down.State != estimate.Fresh || down.Busy || down.UsefulBytes != 0 {
		t.Fatal("misaligned device input", up, down)
	}
	v := r.profile.Snapshot()
	usable := v.Usable[0].Count()
	next, why, err := r.policy.Next(tick, m, usable)
	if err != nil || why != reason || next.Target() != want {
		t.Fatalf("decision %d: target %d reason %d usable %d, want %d/%d, %v, upload %+v", tick.Revision, next.Target(), why, usable, want, reason, err, tick.Directions[0])
	}
	if duplicate, _, err := next.Next(tick, m, usable); err != conductor.ErrInput || next != duplicate {
		t.Fatal("replayed tick")
	}
	if r.policy.Target() != want {
		v.Demand[0].Target = next.Target()
		if err := r.profile.Reconcile(v.Revision, v.Demand, conductor.Assignments{}); err != nil {
			t.Fatal(err)
		}
		if r.profile.Reconcile(v.Revision, v.Demand, conductor.Assignments{}) != conductor.ErrRevision {
			t.Fatal("replayed target")
		}
	}
	r.policy = next
}

// Two complete windows of occupied writers cause expansion. Two distinct
// lost APPEND confirmations then force a reduction. Receiver audits after
// the campaign must not manufacture terminal evidence or another send.
func TestProfileMailboxFeedback(t *testing.T) {
	if testing.Short() {
		t.Skip("local TLS feedback")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	var r feedbackRun
	defer func() {
		cancel()
		r.workers.Wait()
	}()
	var paths [3]feedbackPath
	var cfg [3]TLSConfig
	budget := conductor.ProfileBudget{Count: 3, Sockets: 12}
	for i := range paths {
		cfg[i] = paths[i].fixture(t, ctx)
		budget.PerAccount[i] = 4
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := conductor.NewProfile(budget)
	check(err)
	r.profile = p
	r.policy, err = conductor.NewDemandControl(1, 1, len(paths))
	check(err)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{{Generation: 1, Target: r.policy.Target(), Allowed: 7}}, conductor.Assignments{}))
	life, err := session.NewLifecycle(ctx, []string{"0", "1", "2"})
	check(err)
	const ceiling = 16 * feedbackUnit
	r.model, err = estimate.NewEstimator(1, 1, 5*time.Second, conductor.MinTick, conductor.MaxTick)
	check(err)
	for d := estimate.Upload; d <= estimate.Download; d++ {
		if ok, err := r.model.FoldCounters(estimate.CounterSample{Generation: 1, Direction: d, Window: ceiling}); !ok || err != nil {
			t.Fatal(err)
		}
	}
	r.clock = time.Now()
	r.flight, err = p.Attach(p.Revision(), 0, 0, conductor.Config{Accounts: 3, Unit: feedbackUnit, Ceiling: ceiling, Target: 200 * time.Millisecond})
	check(err)
	check(r.flight.TraceDecisions(true))
	start := func(i int) {
		paths[i].grant = startGrant(t, p, r.flight, life, cfg[i], 0, i, r.clock)
		if life.Status().Owners != p.Snapshot().Sockets {
			t.Fatal("lease mismatch")
		}
	}
	start(0)
	start(1)
	r.tick(t, false, 2, conductor.TargetHold)
	for round := range 2 {
		a, b := r.begin(t, &paths[0]), r.begin(t, &paths[1])
		r.read(t, a)
		r.read(t, b)
		if _, retry, err := r.flight.BeginAvailable(1, estimate.Upload, 0, feedbackUnit, time.Since(r.clock)); err != conductor.ErrBusy || retry != 0 {
			t.Fatal("receipt released a live command")
		}
		if round == 0 {
			r.tick(t, true, 2, conductor.TargetHold)
		} else {
			r.tick(t, true, 3, conductor.TargetExpand)
		}
		r.respond(t, a, false)
		r.respond(t, b, false)
	}
	if v := p.Snapshot(); v.Plan.Granted(0) != 7 || v.Usable[0] != 3 || v.Sockets != 8 {
		t.Fatal("premature expansion")
	}
	start(2)
	var uncertain []*feedbackWrite
	for _, i := range []int{2, 1} {
		w := r.begin(t, &paths[i])
		r.respond(t, w, true)
		uncertain = append(uncertain, w)
		if i == 2 {
			r.tick(t, false, 3, conductor.TargetPending)
		} else {
			r.tick(t, false, 1, conductor.TargetReduce)
		}
	}
	if v := p.Snapshot(); v.Usable[0] != 1 || v.Draining[0] != 6 || v.Failed[0] != 6 || v.Sockets != 12 {
		t.Fatal("lost drain debt")
	}
	tail := r.begin(t, &paths[0])
	r.read(t, tail)
	r.respond(t, tail, false)
	for _, w := range uncertain {
		g := w.grant
		g.verify(t, session.DataReader, w.record, fixtureText(r.fixtureBase+int(w.seq), feedbackUnit))
		recs := g.ledger.Snapshot().Generations[0].Records
		rec := recs[len(recs)-1]
		if rec.ID != w.record || !rec.Received || rec.Terminal || rec.UID != 0 || rec.ReceiptUID != uint32(g.cursor.UID) {
			t.Fatal("lost ambiguous charge")
		}
	}
	// Receipts preceding a tag and delivery audits following ambiguity
	// must not conflate command latency with independently verified data.
	last, err := r.model.Model(time.Since(r.clock))
	check(err)
	measurements := last.Timing.Paths[0].Measurements[estimate.Upload]
	for _, kind := range []estimate.Kind{estimate.AppendCompletion, estimate.ReadCompletion, estimate.VerifiedDelivery} {
		d := measurements[kind][estimate.Loaded]
		ambiguous := 2
		if kind == estimate.ReadCompletion {
			ambiguous = 0
		}
		if d.Count != 5 || d.KnownSizes != 5 || d.Ambiguous != ambiguous || d.Timeouts != 0 {
			t.Fatal("unexpected timing population", kind, d)
		}
	}
	if r.totals.DeliveredBytes != 5*feedbackUnit {
		t.Fatal("wrong delivery credit")
	}
	var history [5]conductor.TickSummary
	n, omitted := r.flight.RecentDecisions(history[:])
	if n != 5 || omitted != 0 {
		t.Fatal("incomplete history")
	}
	for i, h := range history {
		up := h.Directions[estimate.Upload]
		if h.Directions[estimate.Download].Verified != 0 || up.InFlight != 0 ||
			i >= 1 && i <= 2 && (up.BlockedWriters != 2 || up.Verified != 2) ||
			i >= 3 && (up.Ambiguous != 1 || up.Verified != 0) {
			t.Fatal("incorrect tick", i, h)
		}
	}
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}))
	for i, want := range []int32{4, 4, 2} {
		g := paths[i].grant
		g.close()
		check(p.Joined(g.owner))
		if paths[i].commits.Load() != want {
			t.Fatal("unexpected APPEND count", i)
		}
	}
	check(life.Close(ctx))
	check(p.Detach(p.Revision(), r.flight))
	if p.Snapshot().Sockets != 0 || life.Status().Owners != 0 {
		t.Fatal("leaked roles")
	}
}
