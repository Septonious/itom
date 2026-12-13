package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// Use both estimator components on the same local account aggregate.
// Stale capacity, replayed measurements and command latency must not
// substitute for recent, distinct useful deliveries.
type targetFixture struct {
	control DemandControl
	model   *estimate.Estimator
	at      time.Duration
	totals  [2]estimate.Counters
	seq     [2]uint64
}

const targetWindow = 4 << 20

func newTarget(t *testing.T) *targetFixture {
	t.Helper()
	c, err := NewDemandControl(1, 1, 15)
	if err != nil || c.Target() != 8 {
		t.Fatal(err)
	}
	m, err := estimate.NewEstimator(1, 1, 500*ms, MinTick, 500*ms)
	if err != nil {
		t.Fatal(err)
	}
	for d := estimate.Upload; d <= estimate.Download; d++ {
		ok, err := m.FoldCounters(estimate.CounterSample{Generation: 1, Direction: d, Window: targetWindow})
		if !ok || err != nil {
			t.Fatal("baseline", err)
		}
	}
	return &targetFixture{control: c, model: m}
}

// A zero duration is explicit quiet. A negative duration is a timeout.
func (f *targetFixture) evidence(t *testing.T, up, down time.Duration) (Plan, estimate.NetworkModel) {
	t.Helper()
	f.at += MinTick
	p := Plan{Epoch: 1, Revision: uint64(f.at / MinTick), Span: MinTick, At: f.at}
	for i, delay := range [2]time.Duration{up, down} {
		d := estimate.Direction(i)
		v := &p.Directions[i]
		v.Limit = targetWindow
		v.PressureAt = 200 * ms
		s := estimate.CounterSample{Generation: 1, At: f.at, Direction: d, Window: targetWindow}
		if delay != 0 {
			v.BlockedWriters = f.control.Target()
			s.Busy = true
			s.Pending = 65536
			for range 2 {
				f.seq[d]++
				o := estimate.Observation{Generation: 1, Direction: d, Kind: estimate.VerifiedDelivery, Phase: estimate.Loaded, At: f.at, Sequence: f.seq[d], LiteralBytes: 32768}
				f.totals[d].WireBytes += 33000
				if delay < 0 {
					o.Outcome = estimate.Timeout
					v.Timeouts++
				} else {
					o.Duration = delay
					f.totals[d].DeliveredBytes += 32000
					f.totals[d].Completed[estimate.SizeLE48K]++
					f.totals[d].CompletedLiteralBytes[estimate.SizeLE48K] += 32768
					v.Verified++
					v.VerifiedBytes += 32000
					if delay > v.PressureAt {
						v.Late++
						v.PressureLate++
					}
				}
				if ok, err := f.model.Fold(o); err != nil || !ok {
					t.Fatal("timing", err)
				}
			}
		}
		s.Totals = f.totals[d]
		if ok, err := f.model.FoldCounters(s); err != nil || !ok {
			t.Fatal("window", err)
		}
	}
	m, err := f.model.Model(f.at)
	if err != nil {
		t.Fatal(err)
	}
	return p, m
}

func (f *targetFixture) step(t *testing.T, usable int, up, down time.Duration, want int, reason TargetReason) {
	t.Helper()
	p, m := f.evidence(t, up, down)
	next, r, err := f.control.Next(p, m, usable)
	if err != nil || next.Target() != want || r != reason {
		t.Fatalf("at %v got %v %d %v want %d %v", p.At, r, next.Target(), err, want, reason)
	}
	f.control = next
}

func TestTargetResponse(t *testing.T) {
	f := newTarget(t)
	f.step(t, 8, 120*ms, 0, 8, TargetHold)
	f.step(t, 8, 120*ms, 0, 12, TargetExpand)
	f.step(t, 8, 120*ms, 0, 12, TargetPending)
	f.step(t, 9, 120*ms, 0, 12, TargetPending)
	f.step(t, 12, 120*ms, 0, 12, TargetHold)
	f.step(t, 12, 120*ms, 0, 15, TargetExpand)
	// Two distinct bad intervals on one direction override a healthy peer.
	f.step(t, 12, 120*ms, 400*ms, 15, TargetPending)
	f.step(t, 12, 120*ms, 400*ms, 9, TargetReduce)
	f.step(t, 9, 0, -1, 9, TargetHold)
	f.step(t, 9, 0, -1, 7, TargetReduce)
	// Rolling timeout history vetoes recovery until it expires.
	for range 5 {
		f.step(t, 7, 0, 130*ms, 7, TargetHold)
	}
	f.step(t, 7, 0, 130*ms, 8, TargetRestore)
}

func TestTargetIdleAndBurst(t *testing.T) {
	f := newTarget(t)
	for range 12 {
		f.step(t, 8, 120*ms, 0, 8, TargetHold)
		f.step(t, 8, 0, 0, 8, TargetHold)
	}
	f.step(t, 8, 0, 120*ms, 8, TargetHold)
	f.step(t, 8, 0, 120*ms, 12, TargetExpand)
	for range 15 {
		f.step(t, 8, 0, 0, 12, TargetHold)
	}
	f.step(t, 8, 0, 0, 9, TargetIdle)
	for range 15 {
		f.step(t, 8, 0, 0, 9, TargetHold)
	}
	f.step(t, 8, 0, 0, 8, TargetIdle)
}

func TestTargetNoFalseCorroboration(t *testing.T) {
	f := newTarget(t)
	f.step(t, 8, 220*ms, 0, 8, TargetHold)
	f.step(t, 8, 0, 220*ms, 8, TargetHold)
	f.step(t, 8, 0, 0, 8, TargetHold)
	p, m := f.evidence(t, 0, 130*ms)
	// Simulate exactly one late terminal operation accompanied by its
	// overdue signal. One tick cannot remove a mailbox.
	p.Directions[1].Late = 1
	p.Directions[1].PressureLate = 1
	p.Directions[1].NewPressure = 1
	next, r, err := f.control.Next(p, m, 8)
	if err != nil || r != TargetHold || next.Target() != 8 {
		t.Fatal("single receipt", r, err)
	}
	f.control = next
	f.step(t, 8, 0, 130*ms, 8, TargetHold)
	f.step(t, 8, 0, 130*ms, 12, TargetExpand)
}

func TestTargetBadEvidence(t *testing.T) {
	for _, mutate := range []func(*Plan, *estimate.NetworkModel){
		func(_ *Plan, m *estimate.NetworkModel) { m.Capacity.Paths[0][0].Observed.State = estimate.Stale },
		func(_ *Plan, m *estimate.NetworkModel) { m.Capacity.Paths[0][1].Observed.End-- },
		func(_ *Plan, m *estimate.NetworkModel) { m.Capacity.Paths[0][1].Observed.UsefulBytes++ },
		func(p *Plan, _ *estimate.NetworkModel) { p.Directions[0].InFlight++ },
		func(p *Plan, _ *estimate.NetworkModel) { p.Revision++ },
		func(p *Plan, _ *estimate.NetworkModel) { p.Directions[1].Reason = Gap },
	} {
		f := newTarget(t)
		f.step(t, 8, 0, 120*ms, 8, TargetHold)
		p, m := f.evidence(t, 0, 120*ms)
		mutate(&p, &m)
		next, r, err := f.control.Next(p, m, 8)
		if err != nil || r != TargetInsufficient || next.Target() != 8 || next.busy != [2]int{} {
			t.Fatal("grew from missing evidence", err, r)
		}
	}
}

func TestTargetInvalidAndReplay(t *testing.T) {
	f := newTarget(t)
	p, m := f.evidence(t, 120*ms, 0)
	c, _, err := f.control.Next(p, m, 8)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := c.Next(p, m, 8); err != ErrInput || c != n {
		t.Fatal("duplicate")
	}
	m.Generation++
	if n, _, err := f.control.Next(p, m, 8); err != ErrEpoch || f.control != n {
		t.Fatal("generation")
	}
	m.Generation--
	if got := testing.AllocsPerRun(1000, func() { _, _, err = f.control.Next(p, m, 8) }); got != 0 || err != nil {
		t.Fatal(got, err)
	}
}

func TestTargetRealFlight(t *testing.T) {
	fi := newTarget(t)
	d := ProfileDemand{testDemand(0, fi.control.Target(), 0x7fff)}
	p := testProfile(t, testBudget(15, 1), d)
	f, err := p.Attach(p.Revision(), 0, 0, Config{Accounts: 15, Unit: 64 << 10, Ceiling: targetWindow, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	var handles [15]AccountOwner
	var seq uint64
	// All commands finish within this tick. A fixed backlog is offered
	// for the whole busy interval, with one outstanding command per
	// writer. The final admission before a completion detects occupancy.
	step := func(duration time.Duration, saturate bool, want int, reason TargetReason) {
		t.Helper()
		total := fi.control.Target()
		for i := range handles {
			if i >= total && handles[i] != (AccountOwner{}) {
				if err := p.Joined(handles[i]); err != nil {
					t.Fatal(err)
				}
				handles[i] = AccountOwner{}
			} else if i < total && handles[i] == (AccountOwner{}) {
				handles[i] = reserve(t, p, 0, i)
				verifiedPair(t, p, f, handles[i])
			}
		}
		if p.Snapshot().Usable[0].Count() != total {
			t.Fatal("missing capacity")
		}
		var tickets [15]Ticket
		var times [15]time.Duration
		const unit = 32 << 10
		n := total
		if !saturate {
			n = 2
		}
		for i := range n {
			times[i] = fi.at + time.Duration(i/2)*5*ms
			k, retry, err := f.BeginAvailable(1, estimate.Upload, i, unit, times[i])
			if err != nil || k.Path() != i {
				t.Fatal("dispatch", i, err, retry)
			}
			tickets[i] = k
		}
		if saturate {
			if _, retry, err := f.BeginAvailable(1, estimate.Upload, 0, unit, times[n-1]); err != ErrBusy || retry != 0 {
				t.Fatal("no occupancy wait", err, retry)
			}
		}
		for i := range n {
			at := times[i] + duration
			if at > fi.at+MinTick || f.Finish(tickets[i], at, estimate.Measured) != nil || f.WriterDone(tickets[i], true, at) != nil {
				t.Fatal("settlement")
			}
			seq++
			if ok, err := fi.model.Fold(estimate.Observation{Generation: 1, Direction: estimate.Upload, Kind: estimate.VerifiedDelivery, Phase: estimate.Loaded, At: at, Sequence: seq, Duration: duration, LiteralBytes: unit + 128}); !ok || err != nil {
				t.Fatal(err)
			}
			fi.totals[0].DeliveredBytes += unit
			fi.totals[0].WireBytes += unit + 512
			fi.totals[0].Completed[estimate.SizeLE48K]++
			fi.totals[0].CompletedLiteralBytes[estimate.SizeLE48K] += unit + 128
		}
		fi.at += MinTick
		plan, err := f.Tick(1, fi.at)
		if err != nil || (plan.Directions[0].BlockedWriters == total) != saturate {
			t.Fatal("writer accounting", err)
		}
		for i, v := range plan.Directions {
			s := estimate.CounterSample{At: fi.at, Generation: 1, Direction: estimate.Direction(i), Window: v.Limit, Totals: fi.totals[i]}
			if i == 0 {
				s.Busy = true
				s.Pending = uint64(n) * unit
			}
			if ok, err := fi.model.FoldCounters(s); !ok || err != nil {
				t.Fatal(err)
			}
		}
		model, err := fi.model.Model(fi.at)
		if err != nil {
			t.Fatal(err)
		}
		before := p.Snapshot()
		next, r, err := fi.control.Next(plan, model, before.Usable[0].Count())
		if err != nil || r != reason || next.Target() != want {
			t.Fatalf("at %v want %v %d, got %v %d %v", fi.at, reason, want, r, next.Target(), err)
		}
		d[0].Target = next.Target()
		if err := p.Reconcile(before.Revision, d, Assignments{}); err != nil {
			t.Fatal(err)
		}
		fi.control = next
	}
	// A reported backlog alone never establishes writer pressure.
	step(120*ms, false, 8, TargetHold)
	step(120*ms, false, 8, TargetHold)
	step(120*ms, true, 8, TargetHold)
	step(120*ms, true, 12, TargetExpand)
	step(120*ms, true, 12, TargetHold)
	step(120*ms, true, 15, TargetExpand)
	step(210*ms, true, 15, TargetHold)
	step(210*ms, true, 12, TargetReduce)
	step(120*ms, false, 12, TargetHold)
	if p.Snapshot().Sockets != 48 {
		t.Fatal("unreconciled decrease")
	}
}

func TestTargetVetoes(t *testing.T) {
	for _, mutate := range []func(*Plan, *estimate.NetworkModel){
		func(p *Plan, _ *estimate.NetworkModel) { p.Directions[0].BlockedWriters = 7 },
		func(_ *Plan, m *estimate.NetworkModel) {
			m.Timing.Paths[0].Measurements[0][estimate.VerifiedDelivery][estimate.Loaded].State = estimate.Unknown
		},
		func(_ *Plan, m *estimate.NetworkModel) {
			m.Timing.Paths[0].Measurements[0][estimate.VerifiedDelivery][estimate.Loaded].Age = MinTick
		},
		func(_ *Plan, m *estimate.NetworkModel) { m.Capacity.Paths[0][0].Observed.Busy = false },
		func(_ *Plan, m *estimate.NetworkModel) { m.Capacity.Paths[0][0].Pending = 0 },
		func(p *Plan, _ *estimate.NetworkModel) { p.Directions[0].NearLimit = true },
		func(p *Plan, _ *estimate.NetworkModel) { p.Directions[0].Overdue = 1 },
	} {
		f := newTarget(t)
		for range 5 {
			p, m := f.evidence(t, 120*ms, 0)
			mutate(&p, &m)
			next, _, err := f.control.Next(p, m, 8)
			if err != nil || next.Target() != 8 {
				t.Fatal("unauthorized expansion", err)
			}
			f.control = next
		}
	}
}

func TestTargetFloorAndCeiling(t *testing.T) {
	for n := 1; n <= 20; n++ {
		c, err := NewDemandControl(1, 1, n)
		if err != nil || c.Target() != (n+1)/2 {
			t.Fatal(n, c, err)
		}
		f := newTarget(t)
		f.control = c
		for i := range 40 {
			delay := 120 * ms
			if i >= 16 {
				delay = -1
			}
			p, m := f.evidence(t, delay, 0)
			next, _, err := f.control.Next(p, m, f.control.Target())
			if err != nil || next.Target() < 1 || next.Target() > n {
				t.Fatal(n, i, next, err)
			}
			if i == 15 && next.Target() != n || i == 39 && next.Target() != 1 {
				t.Fatal("unreachable limit", n, i, next)
			}
			f.control = next
		}
	}
}

func TestTargetDrainingQueue(t *testing.T) {
	f := newTarget(t)
	vote := func(bytes uint64, want int) {
		t.Helper()
		p, m := f.evidence(t, 120*ms, 0)
		m.Capacity.Paths[0][0].Pending = bytes
		n, _, err := f.control.Next(p, m, f.control.Target())
		if err != nil || n.Target() != want {
			t.Fatal("pending", bytes, "target", n.Target(), want, err)
		}
		f.control = n
	}
	// 64,000 verified bytes. Exactly 1/16 is insufficient.
	vote(4000, 8)
	vote(4000, 8)
	vote(6000, 8)
	vote(5000, 12)
	// First expansion applied. A declining backlog must not trigger a
	// further increase despite sustained busy indications.
	vote(32000, 12)
	vote(16000, 12)
	vote(8000, 12)
	vote(9000, 15)
}
