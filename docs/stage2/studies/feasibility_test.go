package conductor_test

import (
	"fmt"
	"testing"
	"time"

	q "itom.local/engine/qualification"
)

// Necessary bounds for the fixed-release fixture. Neither link queues,
// observers nor pacing can increase the number of completions possible in
// one constant-service interval. Never use these bounds as a passing gate.
const studyCredit = 4 << 20

func roundUp(t, step time.Duration) time.Duration { return (t + step - 1) / step * step }

// Both endpoints in this fixture have symmetric rates. The upload and
// download traverse the same four isolated hop durations in different order.
func serviceFloor(t *testing.T, a, b q.LinkPhase, unit int, grid time.Duration) time.Duration {
	t.Helper()
	var cost time.Duration
	for _, l := range []q.LinkPhase{a, b} {
		if l.UpBPS != l.DownBPS || l.UpBPS == 0 || l.LossPPM != 0 {
			t.Fatal("requires symmetric lossless links")
		}
		for _, n := range []int{unit, 64} {
			duration := time.Duration((uint64(n)*8*uint64(time.Second) + l.UpBPS - 1) / l.UpBPS)
			cost += roundUp(duration+l.RawRTT/2, grid)
		}
	}
	// The publication penalty applies twice. A whole multiple of the
	// scheduling quantum commutes with rounding on either physical leg.
	if a.StoreDelay%grid != 0 {
		t.Fatal("fractional publication grid")
	}
	return cost + 2*a.StoreDelay
}

type floor struct {
	worst time.Duration
	late  int
}

// All messages arriving in [start,end) start with zero outstanding work
// in this optimistic calculation. A write owes one full block of useful
// bytes including all fragments. A concurrency slot cannot return before
// the last hop. A timeout lies outside the interval under consideration.
func (w writeTrial) lower(t *testing.T, c q.Campaign, grid time.Duration) floor {
	t.Helper()
	var result floor
	if len(c.Scenario.Phases) != len(c.PeerPhases) || receiptDeadline <= time.Second || studyCredit%block != 0 || block%w.unit != 0 {
		t.Fatal("fixture changed")
	}
	writes := int(load/w.period) * paths
	next := 0
	for j, phase := range c.Scenario.Phases {
		if phase.At >= load {
			break
		}
		end := phase.At + time.Second
		if phase.At != time.Duration(j)*time.Second || c.PeerPhases[j].At != phase.At || phase.StoreDelay != w.store {
			t.Fatal("unexpected service interval")
		}
		service := serviceFloor(t, phase, c.PeerPhases[j], w.unit, grid)
		if next >= writes {
			break
		}
		start := roundUp(w.ready(next), grid)
		var missed, n int
		for next < writes && w.ready(next) < end {
			release := w.ready(next)
			next++
			n++
			// Covering the first n writes needs at least ceil(n / 64)
			// full service periods on some credit slot even with fragmentation.
			waves := (n*block + studyCredit - 1) / studyCredit
			earliest := min(end, start+time.Duration(waves)*service)
			result.worst = max(result.worst, earliest-release)
			deadline := release + homeTarget
			if deadline <= end {
				possible := int((deadline-start)/service) * (studyCredit / block)
				// This interval's prefixes overlap. Only count the largest
				// unavoidable deficit once. Different intervals are disjoint.
				missed = max(missed, n-possible)
			}
		}
		result.late += missed
	}
	if next != writes {
		t.Fatal("incomplete offer schedule")
	}
	return result
}

func TestIndependentFloor(t *testing.T) {
	for _, grid := range []time.Duration{time.Millisecond, 500 * time.Microsecond, 250 * time.Microsecond} {
		stores := []int{40, 42, 45}
		offers := [][2]int{{27, 0}, {25, 0}, {22, 0}, {21, 0}, {20, 0}, {19, 0}, {20, 19}, {20, 21}}
		if grid == 500*time.Microsecond {
			stores = []int{41, 43, 44}
			offers = [][2]int{{23, 0}, {21, 0}, {20, 0}}
		}
		for _, ms := range stores {
			store := time.Duration(ms) * time.Millisecond
			c, err := q.HomeCampaign("plus", 1, load, store)
			if err != nil {
				t.Fatal(err)
			}
			for _, offer := range offers {
				period, first := offer[0], offer[1]
				units := []int{block}
				if period == 20 && first == 0 {
					units = append(units, block/2)
				}
				for _, aligned := range []bool{false, true} {
					for _, unit := range units {
						w := writeTrial{grid, time.Duration(period) * time.Millisecond, store, aligned, unit, time.Duration(first) * time.Millisecond}
						name := fmt.Sprintf("%v/store%d/period%d/first%d/aligned=%t/unit=%d", grid, ms, period, first, aligned, unit)
						t.Run(name, func(t *testing.T) {
							continuous := w.lower(t, c, time.Nanosecond)
							clocked := w.lower(t, c, grid)
							if continuous.worst > clocked.worst || continuous.late > clocked.late {
								t.Fatal("clock reduced a lower bound")
							}
							t.Logf("FLOOR clock_us=%d store_ms=%d period_ms=%d first_ms=%d aligned=%t unit=%d continuous_ns=%d continuous_late=%d clocked_ns=%d clocked_late=%d", grid/time.Microsecond, ms, period, first, aligned, unit, continuous.worst, continuous.late, clocked.worst, clocked.late)
						})
					}
				}
			}
		}
	}
}

// These are additional holdouts. They never replace the original clocks.
func TestClockHoldout(t *testing.T) {
	for _, grid := range []time.Duration{100 * time.Microsecond, 50 * time.Microsecond} {
		for _, v := range [][3]int{{42, 19, 0}, {45, 19, 0}, {45, 20, 0}, {45, 20, 19}, {45, 20, 21}} {
			for _, aligned := range []bool{false, true} {
				w := writeTrial{grid, time.Duration(v[1]) * time.Millisecond, time.Duration(v[0]) * time.Millisecond, aligned, block, time.Duration(v[2]) * time.Millisecond}
				t.Run(fmt.Sprintf("%v/store%d/period%d/first%d/aligned=%t/unit=%d", grid, v[0], v[1], v[2], aligned, block), func(t *testing.T) {
					c, err := q.HomeCampaign("plus", 1, load, w.store)
					if err != nil {
						t.Fatal(err)
					}
					continuous := w.lower(t, c, time.Nanosecond)
					clocked := w.lower(t, c, grid)
					t.Logf("FLOOR clock_us=%d store_ms=%d period_ms=%d first_ms=%d aligned=%t unit=%d continuous_ns=%d continuous_late=%d clocked_ns=%d clocked_late=%d", grid/time.Microsecond, v[0], v[1], v[2], aligned, block, continuous.worst, continuous.late, clocked.worst, clocked.late)
					w.replay(t, nil)
				})
			}
		}
	}
}
