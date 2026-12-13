package conductor_test

import (
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// After dispatch, [first,end) contains every release still waiting on this
// grid. The same prefix interval can be priced either as a single stalled
// head or as waiting time accumulated by all writes in the queue.
type gridWait struct {
	first, end int32
	mask       uint8
}

type waitTrace struct {
	ready   int
	blocked []gridWait
}

func (x *waitTrace) take(t *testing.T, w writeTrial, f *conductor.Flight, d estimate.Direction, now, retry time.Duration, issued, n int) {
	x.ready = max(issued, x.ready)
	for x.ready < n && w.ready(x.ready) <= now {
		x.ready++
	}
	if issued == x.ready {
		return
	}
	mask := f.AdmissionLimits(d, now)
	if mask == 0 || (retry > now && mask&2 == 0) {
		t.Fatal("unexplained stall", d, now, retry, mask)
	}
	x.blocked = append(x.blocked, gridWait{int32(issued), int32(x.ready), mask})
}

type gridCounts struct {
	fronts, queued, lateFronts, lateQueued int64
}

func (x *waitTrace) finish(t *testing.T, w writeTrial, d int, grants []dispatch, ends []time.Duration) {
	if x.ready != len(grants) || len(ends) != len(grants) {
		t.Fatal("missing offers")
	}
	late := make([]int64, len(grants)+1)
	var progress [paths]time.Duration
	var expected gridCounts
	var actual [64]gridCounts
	var waited, rounding, lateWait, lateRounding, prior time.Duration
	for i, g := range grants {
		r := w.ready(i)
		start := (r + w.grid - 1) / w.grid * w.grid
		first := max(start, prior)
		if g.at < first || g.at%w.grid != 0 {
			t.Fatal("bad grant", i)
		}
		all, head := int64((g.at-start)/w.grid), int64((g.at-first)/w.grid)
		expected.queued += all
		expected.fronts += head
		waited += g.at - r
		rounding += start - r
		progress[i%paths] = max(progress[i%paths], ends[i])
		late[i+1] = late[i]
		if progress[i%paths]-r > homeTarget {
			late[i+1]++
			expected.lateQueued += all
			expected.lateFronts += head
			lateWait += g.at - r
			lateRounding += start - r
		}
		prior = g.at
	}
	var total gridCounts
	for _, s := range x.blocked {
		c := &actual[s.mask]
		c.fronts++
		c.queued += int64(s.end - s.first)
		c.lateFronts += late[s.first+1] - late[s.first]
		c.lateQueued += late[s.end] - late[s.first]
	}
	states := 0
	for mask, c := range actual {
		if c.fronts == 0 {
			continue
		}
		total.fronts += c.fronts
		total.queued += c.queued
		total.lateFronts += c.lateFronts
		total.lateQueued += c.lateQueued
		states++
		t.Logf("STALL dir=%d mask=%d front=%d queue=%d lateFront=%d lateQueue=%d", d, mask, c.fronts, c.queued, c.lateFronts, c.lateQueued)
	}
	if expected != total || waited != rounding+time.Duration(total.queued)*w.grid ||
		lateWait != lateRounding+time.Duration(total.lateQueued)*w.grid {
		t.Fatal("unreconciled waits", d, expected, total)
	}
	t.Logf("WAITS dir=%d states=%d late=%d front=%d lateFront=%d waitNS=%d gridNS=%d lateNS=%d lateGridNS=%d",
		d, states, late[len(grants)], expected.fronts, expected.lateFronts, waited, rounding, lateWait, lateRounding)
}
