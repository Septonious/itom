package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// Two consecutive windows straddle the configured 200 ms target while
// staying well below the adaptive pressure threshold. Keep absolute late
// counts intact. Every tick uses fresh counters and the real estimator.
func (f *targetFixture) mixed(t *testing.T, direction estimate.Direction, active int, delayed int, occupied bool) TargetReason {
	t.Helper()
	f.at += MinTick
	p := Plan{Epoch: 1, Revision: uint64(f.at / MinTick), Span: MinTick, At: f.at}
	for i := range p.Directions {
		d := estimate.Direction(i)
		v := &p.Directions[i]
		v.Limit = targetWindow
		v.PressureAt = 275 * ms
		counter := estimate.CounterSample{Generation: 1, At: f.at, Direction: d, Window: targetWindow}
		if d == direction {
			counter.Busy = true
			counter.Pending = 65536
			if occupied {
				v.BlockedWriters = active
			}
			for j := range max(2, active) {
				elapsed := 195 * time.Millisecond
				if j < delayed {
					elapsed = 202 * time.Millisecond
					v.Late++
				}
				f.seq[i]++
				o := estimate.Observation{Generation: 1, At: f.at, Direction: d, Kind: estimate.VerifiedDelivery, Phase: estimate.Loaded,
					Sequence: f.seq[i], Duration: elapsed, LiteralBytes: 16384}
				if ok, err := f.model.Fold(o); !ok || err != nil {
					t.Fatal(err)
				}
				c := &f.totals[i]
				c.Completed[estimate.ClassifyLiteral(o.LiteralBytes)]++
				c.CompletedLiteralBytes[estimate.ClassifyLiteral(o.LiteralBytes)] += o.LiteralBytes
				c.DeliveredBytes += o.LiteralBytes
				c.WireBytes += o.LiteralBytes
				v.Verified++
				v.VerifiedBytes += o.LiteralBytes
			}
		}
		counter.Totals = f.totals[d]
		if ok, err := f.model.FoldCounters(counter); !ok || err != nil {
			t.Fatal(err)
		}
	}
	model, err := f.model.Model(f.at)
	if err != nil {
		t.Fatal(err)
	}
	next, reason, err := f.control.Next(p, model, active)
	if err != nil {
		t.Fatal(err)
	}
	f.control = next
	return reason
}

func TestTargetRecoverOccupied(t *testing.T) {
	for _, start := range []int{1, 2, 3, 4, 6, 7} {
		f := newTarget(t)
		f.control.target = start
		for i, want := range []TargetReason{TargetHold, TargetRestore, TargetPending, TargetPending} {
			got := f.mixed(t, estimate.Upload, start, 1, true)
			if got != want {
				t.Fatalf("start %d step %d got %d want %d", start, i, got, want)
			}
		}
		if f.control.Target() != min(8, start+min(start, 3)) {
			t.Fatal("unbounded step", start, f.control.Target())
		}
	}
}

func TestTargetRecoverVetoes(t *testing.T) {
	for _, v := range []struct {
		target, late       int
		alternate, blocked bool
	}{
		{8, 1, false, true},  // no expansion over baseline with late writes
		{4, 1, true, true},   // different directions are not corroboration
		{4, 1, false, false}, // no writer constraint
		{4, 4, false, true},  // nothing came back on time
	} {
		f := newTarget(t)
		f.control.target = v.target
		for i := range 10 {
			dir := estimate.Upload
			if v.alternate && i%2 == 1 {
				dir = estimate.Download
			}
			if got := f.mixed(t, dir, v.target, v.late, v.blocked); got != TargetHold || f.control.Target() != v.target {
				t.Fatal("unexpected recovery", v, i, got)
			}
		}
	}
}
