package conductor

import (
	"reflect"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestDecisionHistoryIsolation(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 3), testDemand(1, 1, 4)}
	p := testProfile(t, testBudget(3, 1), d)
	f, g := attach(t, p, 0), attach(t, p, 1)
	first := reserve(t, p, 0, 0)
	pair := verifiedPair(t, p, f, first)
	if pair[1].SetReady(false, 0) != nil {
		t.Fatal("pause")
	}
	second := reserve(t, p, 0, 1)
	verifiedPair(t, p, g, reserve(t, p, 1, 2))
	var a [DecisionHistory + 1]TickSummary
	if n, o := f.RecentDecisions(a[:]); n != 0 || o != 0 || f.binding.history != nil {
		t.Fatal("unexpected history")
	}
	if f.TraceDecisions(true) != nil {
		t.Fatal("enable")
	}
	k := writerGrant(t, f, estimate.Upload, 0, 0)
	if f.WriterDone(k, true, ms) != nil || f.Finish(k, 130*ms, estimate.Measured) != nil {
		t.Fatal("receipt")
	}
	for step := 1; step <= DecisionHistory+7; step++ {
		now := time.Duration(step) * MinTick
		plan, err := f.Tick(1, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Tick(1, now); err != ErrInput {
			t.Fatal("duplicate tick accepted")
		}
		if f.TraceDecisions(true) != nil {
			t.Fatal("re-enable")
		}
		if step == 1 {
			n, o := f.RecentDecisions(a[:])
			v := a[0]
			if n != 1 || o != 0 || v.At != now || v.Span != MinTick || v.Target != 200*ms || v.Requested != 2 || v.Granted != 2 ||
				v.Starting != 1 || v.Usable != 1 || v.Ready != [2]int{1, 0} || v.Directions != plan.Directions || v.Directions[0].Verified != 1 {
				t.Fatal("unexpected first event", v, n, o)
			}
			if p.Failed(second) != nil {
				t.Fatal("failure")
			}
		}
	}
	for _, size := range []int{0, 1, 3, 15, 126, 127, 128, 129} {
		n, omitted := f.RecentDecisions(a[:size])
		if n != min(size, DecisionHistory) || omitted != uint64(DecisionHistory+7-n) {
			t.Fatal("incorrect retention", n, omitted)
		}
		for i, item := range a[:n] {
			if item.At != time.Duration(omitted+1+uint64(i))*MinTick || item.Draining != 1 || item.Failed != 1 || item.Starting != 0 || item.Directions[0].Verified != 0 {
				t.Fatalf("size %d, index %d, event %+v", size, i, item)
			}
			a[i] = TickSummary{}
		}
	}
	if n, _ := g.RecentDecisions(a[:]); n != 0 {
		t.Fatal("cross-device history")
	}
	old := f.binding.history
	if f.TraceDecisions(false) != nil || old.ticks != [DecisionHistory]TickSummary{} {
		t.Fatal("disable did not clear storage")
	}
	if f.TraceDecisions(true) != nil {
		t.Fatal("new history")
	}
	if n, o := f.RecentDecisions(a[:]); n != 0 || o != 0 {
		t.Fatal("old history restored")
	}
	if _, err := f.Tick(1, f.tick+MinTick); err != nil {
		t.Fatal(err)
	}
	d[0].Generation++
	updateProfile(t, p, d)
	if n, o := f.RecentDecisions(a[:]); n != 0 || o != 0 || f.TraceDecisions(true) != ErrEpoch {
		t.Fatal("history crossed generations")
	}
	if p.Joined(first) != nil || p.Joined(second) != nil || p.Detach(p.Revision(), f) != nil {
		t.Fatal("failed drain")
	}
}

func decisionFlight(t testing.TB) *Flight {
	t.Helper()
	p, err := NewProfile(testBudget(15, 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Reconcile(p.Revision(), ProfileDemand{testDemand(0, 8, 0x7fff)}, Assignments{}); err != nil {
		t.Fatal(err)
	}
	f, err := p.Attach(p.Revision(), 0, 0, Config{Accounts: 15, Unit: 64 << 10, Ceiling: 4 << 20, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		h, err := p.Reserve(p.Revision(), 0, i)
		if err != nil || p.Verified(h) != nil {
			t.Fatal("owner", err)
		}
		for d := range 2 {
			w, err := f.BindAccountWriter(h, estimate.Direction(d), 0)
			if err != nil || w.SetReady(true, 0) != nil {
				t.Fatal("writer", err)
			}
		}
	}
	return f
}

func TestDecisionHistoryPassive(t *testing.T) {
	a, b := decisionFlight(t), decisionFlight(t)
	if b.TraceDecisions(true) != nil {
		t.Fatal("enable")
	}
	for i := range 400 {
		at := time.Duration(i) * MinTick
		for _, f := range []*Flight{a, b} {
			k, _, err := f.BeginAvailable(1, estimate.Direction(i%2), i%8, 4096, at)
			if err != nil || f.WriterDone(k, true, at+ms) != nil {
				t.Fatal("work", err)
			}
			result := estimate.Measured
			if i%9 == 0 {
				result = estimate.Timeout
			}
			if err = f.Finish(k, at+time.Duration(125+i%120)*ms, result); err != nil {
				t.Fatal(err)
			}
		}
		p, e := a.Tick(1, at+MinTick)
		q, err := b.Tick(1, at+MinTick)
		if e != nil || err != nil || p != q {
			t.Fatal("tracing changed decision", i)
		}
	}
	var dst [4]TickSummary
	for _, f := range []*Flight{a, b} {
		if n := testing.AllocsPerRun(500, func() {
			if _, e := f.Tick(1, f.tick+MinTick); e != nil {
				t.Fatal(e)
			}
			f.RecentDecisions(dst[:])
		}); n != 0 {
			t.Fatalf("scheduled %g allocations", n)
		}
	}
}

func BenchmarkDecisionHistory(b *testing.B) {
	for _, mode := range []string{"off", "on", "on-copy4"} {
		b.Run(mode, func(b *testing.B) {
			f := decisionFlight(b)
			if err := f.TraceDecisions(mode != "off"); err != nil {
				b.Fatal(err)
			}
			var dst [4]TickSummary
			b.ReportAllocs()
			for b.Loop() {
				if _, err := f.Tick(1, f.tick+MinTick); err != nil {
					b.Fatal(err)
				}
				if mode == "on-copy4" {
					f.RecentDecisions(dst[:])
				}
			}
			if mode != "off" {
				b.ReportMetric(float64(reflect.TypeFor[decisionLog]().Size()), "state-B")
			}
		})
	}
}

// A parked device can detach without a generation change. Neither it
// nor a fixed flight may read or start another owner's history.
func TestDecisionHistoryDetach(t *testing.T) {
	d := ProfileDemand{testDemand(0, 0, 1)}
	p := testProfile(t, testBudget(1, 1), d)
	f := attach(t, p, 0)
	if f.TraceDecisions(true) != nil {
		t.Fatal("enable")
	}
	if _, err := f.Tick(1, MinTick); err != nil {
		t.Fatal(err)
	}
	if err := p.Detach(p.Revision(), f); err != nil {
		t.Fatal(err)
	}
	next := attach(t, p, 0)
	var buf [1]TickSummary
	if f.TraceDecisions(true) != ErrEpoch || next.TraceDecisions(true) != nil {
		t.Fatal("detached owner")
	}
	for _, x := range []*Flight{next, f} {
		if n, omitted := x.RecentDecisions(buf[:]); n != 0 || omitted != 0 {
			t.Fatal("history retained")
		}
	}
	fixed, err := NewFlight(1, 0, f.cfg)
	if err != nil || fixed.TraceDecisions(true) != ErrInput {
		t.Fatal("fixed flight")
	}
}
