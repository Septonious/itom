package conductor

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func feedbackCounters(t testing.TB, e *estimate.Estimator, tick Plan, delivered uint64) {
	t.Helper()
	for i, v := range tick.Directions {
		s := estimate.CounterSample{Generation: 1, Direction: estimate.Direction(i), At: tick.At, Window: v.Limit, InFlight: v.InFlight}
		if i == int(estimate.Download) && delivered != 0 {
			s.Totals.DeliveredBytes = delivered
			s.Busy, s.Pending = true, 128
		}
		if ok, err := e.FoldCounters(s); err != nil || !ok {
			t.Fatal("fold counters", err)
		}
	}
}

func demandPair(t *testing.T) (*Profile, [2]*Flight, [2]*estimate.Estimator) {
	t.Helper()
	p := testProfile(t, testBudget(4, 1), ProfileDemand{testDemand(0, 2, 15), testDemand(1, 2, 15)})
	var flights [2]*Flight
	var inputs [2]*estimate.Estimator
	for i := range flights {
		f := attach(t, p, i)
		m, err := f.EnableDemand(1, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		feedbackCounters(t, m, Plan{}, 0)
		flights[i], inputs[i] = f, m
	}
	return p, flights, inputs
}

func TestApplyDemandHandoff(t *testing.T) {
	var beforeJoin ProfileView
	for _, reverse := range []bool{false, true} {
		p, flights, inputs := demandPair(t)
		left, right := flights[0], flights[1]
		var owners [4]AccountOwner
		for i := range owners {
			owners[i] = reserve(t, p, i/2, i)
			verifiedPair(t, p, flights[i/2], owners[i])
		}
		var held Ticket
		for round := range 2 {
			at := time.Duration(round) * MinTick
			failed := writerGrant(t, left, estimate.Upload, 0, at)
			if round == 1 {
				held = writerGrant(t, left, estimate.Upload, 1, at+10*ms)
			}
			if left.Finish(failed, at+180*ms, estimate.Timeout) != nil || left.WriterDone(failed, true, at+180*ms) != nil {
				t.Fatal("failure")
			}
			a := writerGrant(t, right, estimate.Download, 2, at)
			b := writerGrant(t, right, estimate.Download, 3, at+10*ms)
			if _, retry, err := right.BeginAvailable(1, estimate.Download, 2, 64, at+11*ms); err != ErrBusy || retry != 0 {
				t.Fatal("missing contention")
			}
			for j, k := range []Ticket{a, b} {
				end := at + time.Duration(120+10*j)*ms
				if right.WriterDone(k, true, end) != nil || right.Finish(k, end, estimate.Measured) != nil {
					t.Fatal("delivery")
				}
				ok, err := inputs[1].Fold(estimate.Observation{Generation: 1, Direction: estimate.Download, Phase: estimate.Loaded,
					Kind: estimate.VerifiedDelivery, Sequence: k.id, At: end, Duration: 120 * ms, LiteralBytes: 64})
				if err != nil || !ok {
					t.Fatal("measurement", err)
				}
			}
			for i, f := range flights {
				tick, err := f.Tick(1, at+MinTick)
				if err != nil {
					t.Fatal(err)
				}
				feedbackCounters(t, inputs[i], tick, uint64(i*(round+1)*128))
			}
			revision := p.Revision()
			due := flights
			if reverse {
				due[0], due[1] = due[1], due[0]
			}
			why, err := p.ApplyDemand(revision, due[:]...)
			if err != nil {
				t.Fatal(err)
			}
			if round == 0 {
				if why[0] != TargetHold || why[1] != TargetHold || p.Revision() != revision {
					t.Fatal("unnecessary replan", why)
				}
				if _, err := p.ApplyDemand(revision, due[:]...); err != ErrInput {
					t.Fatal("duplicate window")
				}
			} else if why[0] != TargetReduce || why[1] != TargetExpand || p.Revision() != revision+1 {
				t.Fatal("non-atomic decision", why)
			}
		}
		v := p.Snapshot()
		if v.Demand[0].Target != 1 || v.Demand[1].Target != 3 || v.Plan.Granted(0) != 1 || v.Plan.Granted(1) != 14 ||
			v.Draining[0] != 2 || v.Usable[0] != 1 || v.Usable[1] != 12 || v.Sockets != 16 {
			t.Fatal("incorrect handoff", v)
		}
		if reverse && beforeJoin != v {
			t.Fatal("order-dependent decision")
		}
		beforeJoin = v
		if _, err := p.Reserve(v.Revision, 1, 1); err != ErrBusy || p.Joined(owners[1]) != ErrBusy {
			t.Fatal("unearned reuse")
		}
		if left.Finish(held, 510*ms, estimate.Measured) != nil || p.Joined(owners[1]) != ErrBusy ||
			left.WriterDone(held, true, 520*ms) != nil || p.Joined(owners[1]) != nil {
			t.Fatal("settlement")
		}
		replacement := reserve(t, p, 1, 1)
		verifiedPair(t, p, right, replacement)
		if p.Snapshot().Usable[1] != 14 || p.Failed(owners[1]) != ErrRevision {
			t.Fatal("replacement")
		}
	}
}

func TestApplyDemandFences(t *testing.T) {
	p, flights, inputs := demandPair(t)
	f, g := flights[0], flights[1]
	if _, err := g.EnableDemand(1, time.Second); err != ErrBusy {
		t.Fatal("double opt-in")
	}
	for i, h := range flights {
		tick, err := h.Tick(1, MinTick)
		if err != nil {
			t.Fatal(err)
		}
		feedbackCounters(t, inputs[i], tick, 0)
	}
	original := p.Snapshot()
	for _, due := range [][]*Flight{nil, {nil}, {f, f}, {f, nil}, {f, writerFlight(t, 4)}, make([]*Flight, ProfileDevices+1)} {
		if _, err := p.ApplyDemand(p.Revision(), due...); err == nil {
			t.Fatal("accepted malformed batch")
		}
	}
	// An error while sampling the second device must not consume the first.
	if err := inputs[1].Reset(2); err != nil {
		t.Fatal(err)
	}
	if why, err := p.ApplyDemand(p.Revision(), f, g); err != ErrEpoch || why != ([ProfileDevices]TargetReason{}) ||
		p.Snapshot() != original || f.binding.feedback.control.revision != 0 {
		t.Fatal("partial decision", err)
	}
	if _, err := p.ApplyDemand(p.Revision(), f); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Tick(1, 2*MinTick); err != nil {
		t.Fatal(err)
	}
	d := original.Demand
	d[1].Allowed = 14
	updateProfile(t, p, d)
	if g.binding.feedback != nil || f.binding.feedback == nil {
		t.Fatal("wrong override scope")
	}
	for _, rev := range []uint64{original.Revision, p.Revision()} {
		if _, err := p.ApplyDemand(rev, f); err != ErrRevision {
			t.Fatal("stale profile tick accepted")
		}
	}
	if _, err := g.EnableDemand(1, time.Second); err != ErrBusy {
		t.Fatal("late enable")
	}
	if err := p.Detach(p.Revision(), f); err != nil || f.binding.feedback != nil {
		t.Fatal("detached observations retained")
	}
	if _, err := f.EnableDemand(1, time.Second); err != ErrRevision {
		t.Fatal("reattached stale flight")
	}
}

func TestApplyDemandMissingAndSkewed(t *testing.T) {
	p, flights, _ := demandPair(t)
	f, g := flights[0], flights[1]
	if _, err := f.Tick(1, MinTick); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Tick(1, MinTick+ms); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyDemand(p.Revision(), f, g); err != ErrInput {
		t.Fatal("mixed decision times")
	}
	if why, err := p.ApplyDemand(p.Revision(), f); err != nil || why[0] != TargetInsufficient {
		t.Fatal("unobserved window", why, err)
	}
}

func TestApplyDemandSameInstant(t *testing.T) {
	for _, settle := range []bool{false, true} {
		p, flights, inputs := demandPair(t)
		f := flights[0]
		verifiedPair(t, p, f, reserve(t, p, 0, 0))
		var k Ticket
		if settle {
			k = writerGrant(t, f, up, 0, 0)
		}
		tick, err := f.Tick(1, MinTick)
		if err != nil {
			t.Fatal(err)
		}
		feedbackCounters(t, inputs[0], tick, 0)
		if settle {
			if err := f.Finish(k, MinTick, estimate.Measured); err != nil {
				t.Fatal(err)
			}
		} else {
			writerGrant(t, f, up, 0, MinTick)
		}
		if _, err := p.ApplyDemand(p.Revision(), f); err != ErrInput {
			t.Fatal("superseded tick", settle)
		}
	}
}

func TestEnableDemand(t *testing.T) {
	if _, err := writerFlight(t, 3).EnableDemand(1, time.Second); err != ErrRevision {
		t.Fatal("unbound flight")
	}
	d := ProfileDemand{testDemand(0, 2, 3)}
	p := testProfile(t, testBudget(4, 1), d)
	f, err := p.Attach(p.Revision(), 0, 10*time.Second, Config{Accounts: 4, Unit: 1024, Ceiling: 16384, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.EnableDemand(1, time.Second); err != ErrInput {
		t.Fatal("target ignores allowed inventory")
	}
	d[0].Allowed = 7
	updateProfile(t, p, d)
	if _, err = f.EnableDemand(3, time.Second); err != ErrInput {
		t.Fatal("invalid minimum")
	}
	if _, err = f.EnableDemand(1, MinTick); err != estimate.ErrCapacity {
		t.Fatal("ttl outside estimator bounds")
	}
	m, err := f.EnableDemand(1, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	feedbackCounters(t, m, Plan{At: 10 * time.Second}, 0)
	tick, err := f.Tick(1, 10*time.Second+MinTick)
	if err != nil {
		t.Fatal(err)
	}
	feedbackCounters(t, m, tick, 0)
	if why, err := p.ApplyDemand(p.Revision(), f); err != nil || why[0] != TargetHold {
		t.Fatal("delayed attachment", why, err)
	}
	d[0].Generation++
	updateProfile(t, p, d)
	if f.binding.feedback != nil {
		t.Fatal("carried observations into new epoch")
	}
}

func BenchmarkProfileDemand(b *testing.B) {
	for _, n := range []int{1, 20, 50} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			p, err := NewProfile(testBudget(15, 1))
			if err != nil {
				b.Fatal(err)
			}
			var demand ProfileDemand
			for i := range n {
				demand[i] = testDemand(i/5, 8, 0x7fff)
			}
			if err = p.Reconcile(p.Revision(), demand, Assignments{}); err != nil {
				b.Fatal(err)
			}
			flights := make([]*Flight, n)
			for i := range n {
				f, err := p.Attach(p.Revision(), i, 0, Config{Accounts: 15, Unit: 65536, Ceiling: 4 << 20, Target: 200 * ms})
				if err != nil {
					b.Fatal(err)
				}
				m, err := f.EnableDemand(1, time.Second)
				if err != nil {
					b.Fatal(err)
				}
				feedbackCounters(b, m, Plan{}, 0)
				flights[i] = f
			}
			step := func(at time.Duration) {
				for _, f := range flights {
					tick, err := f.Tick(1, at)
					if err != nil {
						b.Fatal(err)
					}
					feedbackCounters(b, f.binding.feedback.observations, tick, 0)
				}
				if _, err := p.ApplyDemand(p.Revision(), flights...); err != nil {
					b.Fatal(err)
				}
			}
			step(MinTick)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				step(time.Duration(i+2) * MinTick)
			}
		})
	}
}

// A vacancy is not a change in demand. Rebuild the desired assignments
// after a failure, even if no policy has enough evidence to change its
// target. Never retry the failed slot or discharge its outstanding debt.
func TestApplyDemandVacancy(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4, 15} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			mask := Accounts(1<<n) - 1
			count := (n + 1) / 2
			budget := testBudget(n, 1)
			budget.Sockets = count * RolesPerAccount
			p := testProfile(t, budget, ProfileDemand{testDemand(0, count, mask)})
			f := attach(t, p, 0)
			m, err := f.EnableDemand(1, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			feedbackCounters(t, m, Plan{}, 0)
			var failed AccountOwner
			for path := range count {
				h := reserve(t, p, 0, path)
				if path == 0 {
					failed = h
				}
				verifiedPair(t, p, f, h)
			}
			k := writerGrant(t, f, estimate.Upload, 0, 0)
			if err := f.WriterDone(k, false, ms); err != nil {
				t.Fatal(err)
			}
			start := p.Revision()
			for i := 1; i <= 2; i++ {
				tick, err := f.Tick(1, time.Duration(i)*MinTick)
				if err != nil {
					t.Fatal(err)
				}
				feedbackCounters(t, m, tick, 0)
				if _, err = p.ApplyDemand(p.Revision(), f); err != nil {
					t.Fatal(err)
				}
				v := p.Snapshot()
				want := Accounts(1<<min(n, count+1)) - 2
				if v.Plan.Granted(0) != want || v.Failed[0] != 1 || v.Draining[0] != 1 ||
					v.Sockets != budget.Sockets || v.Demand[0].Target != count || v.Revision != start+1 {
					t.Fatalf("%d accounts tick %d: desired %b want %b failed %b draining %b target %d revision %d expected %d",
						n, i, v.Plan.Granted(0), want, v.Failed[0], v.Draining[0], v.Demand[0].Target, v.Revision, start+1)
				}
			}
			if n > 1 {
				if _, err := p.Reserve(p.Revision(), 0, count); err != ErrBusy {
					t.Fatal("overbooked")
				}
			}
			if p.Joined(failed) != ErrBusy || f.Finish(k, 2*MinTick, estimate.Ambiguous) != nil || p.Joined(failed) != nil {
				t.Fatal("unsettled command or receipt")
			}
			if n > 1 {
				verifiedPair(t, p, f, reserve(t, p, 0, count))
			}
			v := p.Snapshot()
			if v.Usable[0] != v.Plan.Granted(0) || v.Failed[0] != 1 || v.Draining[0] != 0 ||
				v.Sockets != v.Usable[0].Count()*RolesPerAccount {
				t.Fatal("wrong replacement")
			}
			if _, err := p.Reserve(v.Revision, 0, 0); err != ErrBudget {
				t.Fatal("implicit retry")
			}
		})
	}
}
