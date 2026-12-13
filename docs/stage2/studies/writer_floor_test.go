package conductor_test

import (
	"testing"
	"time"

	q "itom.local/engine/qualification"
)

// Optimistic service in the eight-writer, full-block fixture. Use FIFO
// serialization on the first hop. Ignore observer traffic, later link
// contention, per-path credit limits and controller pacing.
type floorLink struct {
	serial [2]time.Duration // useful block and receipt
	delay  []time.Duration  // propagation at the serialization finish
}

func ownerLink(t *testing.T, phases []q.LinkPhase, store time.Duration) floorLink {
	t.Helper()
	if len(phases) < int((load+drain)/time.Second)+1 {
		t.Fatal("short schedule")
	}
	rate := phases[0].UpBPS
	if rate == 0 {
		t.Fatal("no service")
	}
	var l floorLink
	for i, p := range phases {
		if p.At != time.Duration(i)*time.Second || p.UpBPS != rate || p.DownBPS != rate || p.LossPPM != 0 || p.StoreDelay != store || p.RawRTT < 0 || p.RawRTT >= time.Second {
			t.Fatal("unexpected phase", i, p)
		}
		l.delay = append(l.delay, p.RawRTT/2)
	}
	for i, n := range []uint64{block, 64} {
		l.serial[i] = time.Duration((8*n*uint64(time.Second) + rate - 1) / rate)
	}
	return l
}

// The finish of transmission can move into a faster propagation phase.
// Permit free waiting up to the next boundary. Still later boundaries
// cannot improve this bound because each propagation delay is < 1 s.
func (l floorLink) arrival(finish time.Duration) time.Duration {
	phase := int(finish / time.Second)
	return min(finish+l.delay[phase], time.Duration(phase+1)*time.Second+l.delay[phase+1])
}

func tickFloor(at, grid time.Duration) time.Duration { return (at + grid - 1) / grid * grid }

// In a half-open pause, eight grants require at least one repeated
// writer when only seven are available. The next grant can always
// optimistically use the paused writer at the instant of return.
func (v *writerReplay) available(at, seventh, gap time.Duration) time.Duration {
	start := at/(20*time.Second)*(20*time.Second) + 10*time.Second
	end := start + v.outage
	if at < start || at >= end {
		return at
	}
	if v.shared {
		return end
	}
	if seventh >= start {
		return min(end, max(at, seventh+gap))
	}
	return at
}

type floorTotals struct {
	late  int
	worst time.Duration
}

func (v *writerReplay) bounds(t *testing.T, grid time.Duration, links [2]floorLink, direction int, w writeTrial, observed []time.Duration) floorTotals {
	t.Helper()
	const ms = time.Millisecond
	const credit = (4 << 20) / block
	if paths != 8 || block != 65536 || homeTarget != 200*ms || receiptDeadline <= time.Second {
		t.Fatal("unexpected replay limits")
	}
	if w.unit != block || len(observed) != int(load/w.period)*paths || v.spacing%w.grid != 0 || v.outage%w.grid != 0 {
		t.Fatal("unexpected schedule")
	}
	first, second := links[direction], links[1-direction]
	gap := v.spacing
	var starts [paths]time.Duration
	var finish [credit]time.Duration
	var issued, serialized, previous time.Duration
	var totals floorTotals
	for i, actual := range observed {
		release := w.ready(i)
		// In issue order a ninth command needs one of eight owners
		// again. A 65th block needs one of 64 receipt credits again.
		at := max(issued, tickFloor(release, grid), finish[i%credit])
		if i >= paths {
			at = max(at, starts[i%paths]+gap)
		}
		issued = v.available(at, starts[(i+1)%paths], gap)
		starts[i%paths] = issued
		// The first hop is FIFO in issue order. All later hops permit
		// an empty link per operation, even if receipts overtake.
		serialized = max(issued, serialized) + first.serial[0]
		end := tickFloor(first.arrival(serialized)+w.store, grid)
		end = tickFloor(second.arrival(end+second.serial[0]), grid)
		end = tickFloor(second.arrival(end+second.serial[1])+w.store, grid)
		end = tickFloor(first.arrival(end+first.serial[1]), grid)
		if end < previous || end-issued >= receiptDeadline || end >= load+drain {
			t.Fatal("unusable receipt floor", i)
		}
		if actual < end {
			t.Fatalf("write %d returned at %s before %s floor %s", i, actual, grid, end)
		}
		finish[i%credit], previous = end, end
		totals.worst = max(totals.worst, end-release)
		if end-release > homeTarget {
			totals.late++
		}
	}
	return totals
}

// The supplementary runner inserts this check only after all simulation
// and delivery have finished. No timing or controller input is changed.
func (v *writerReplay) checkOwnerFloor(t *testing.T, w writeTrial, c q.Campaign, d int, observed []time.Duration) {
	links := [2]floorLink{ownerLink(t, c.Scenario.Phases, w.store), ownerLink(t, c.PeerPhases, 0)}
	ideal := v.bounds(t, time.Nanosecond, links, d, w, observed)
	clocked := v.bounds(t, w.grid, links, d, w, observed)
	t.Logf("BOUND dir=%d count=%d ideal_ns=%d ideal_late=%d clocked_ns=%d clocked_late=%d", d, len(observed), ideal.worst, ideal.late, clocked.worst, clocked.late)
}

func TestOwnerFloorEdges(t *testing.T) {
	const ms = time.Millisecond
	l := floorLink{delay: []time.Duration{20 * ms, 8 * ms, 15 * ms}}
	if l.arrival(997*ms) != 1008*ms || l.arrival(time.Second) != 1008*ms || l.arrival(1999*ms) != 2007*ms {
		t.Fatal("propagation boundary")
	}
	v := writerReplay{outage: 73 * ms, shared: true}
	if v.available(10*time.Second, 0, 12*ms) != 10073*ms || v.available(30073*ms, 0, 12*ms) != 30073*ms || v.available(9999*ms, 0, 12*ms) != 9999*ms {
		t.Fatal("shared endpoint")
	}
	v.shared = false
	if v.available(10004*ms, 9999*ms, 12*ms) != 10004*ms || v.available(10005*ms, 10001*ms, 12*ms) != 10013*ms || v.available(50070*ms, 50065*ms, 12*ms) != 50073*ms {
		t.Fatal("isolated endpoint")
	}
}
