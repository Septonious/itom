package conductor_test

import (
	"testing"
	"time"
)

// A matched clock sensitivity control. Keep admission, sink observation,
// receipts and every decision on the original grid. Only the two internal
// publication arrivals can release the following leg between grid points.
// Exact ties remain in the original order. No pacing or service is bypassed.
type publications struct {
	due   []int
	count [2]int
	early [2]time.Duration
}

func (r *publications) relay(t *testing.T, b *bidirectional) {
	now := b.now
	r.due = r.due[:0]
	for i := range b.events {
		e := &b.events[i]
		if (e.hop != 1 && e.hop != 3) || e.dropped || e.due >= now {
			continue
		}
		if e.due <= now-b.quantum || e.expired {
			t.Fatal("stale internal event")
		}
		// Usually at most one event per grid. Keep publication order when
		// two distinct delays straddle a change in propagation.
		j := len(r.due)
		r.due = append(r.due, i)
		for j > 0 && b.events[r.due[j-1]].due > e.due {
			r.due[j] = r.due[j-1]
			j--
		}
		r.due[j] = i
	}
	for _, i := range r.due {
		e := &b.events[i]
		b.now = e.due
		index := e.hop / 2
		r.count[index]++
		r.early[index] += now - e.due
		b.send(t, e)
		if e.due < now || e.dropped {
			t.Fatal("unobserved event before next grid")
		}
	}
	b.now = now
}

func (r *publications) report(t *testing.T, grid time.Duration, n int) {
	for i, k := range r.count {
		if k <= 0 || k > n || r.early[i] <= 0 || r.early[i] >= time.Duration(k)*grid {
			t.Fatal("missing publication evidence", k, n)
		}
	}
	t.Logf("RELAY eligible=%d data=%d receipt=%d dataNS=%d receiptNS=%d", n, r.count[0], r.count[1], r.early[0], r.early[1])
}
