package conductor_test

import (
	"slices"
	"testing"
	"time"

	q "itom.local/engine/qualification"
)

// One successful grant per whole application write. The writer that sent
// a write need not match the original stream on which it must be released.
type dispatch struct {
	path int
	at   time.Duration
}

type breakdown struct {
	ordered, service                              []time.Duration
	waitOnly, serviceOnly, both, joint, orderOnly int
	held                                          int
	maxWait, maxHold                              time.Duration
}

func (b *breakdown) record(wait, service, hold time.Duration) {
	b.ordered = append(b.ordered, wait+service+hold)
	b.service = append(b.service, service)
	b.maxWait = max(b.maxWait, wait)
	b.maxHold = max(b.maxHold, hold)
	if hold > 0 {
		b.held++
	}
	// Disjoint sufficient conditions. "Joint" means both components
	// fit the budget separately but their sum does not.
	switch {
	case wait+service+hold <= homeTarget:
	case wait+service <= homeTarget:
		b.orderOnly++
	case wait > homeTarget && service > homeTarget:
		b.both++
	case wait > homeTarget:
		b.waitOnly++
	case service > homeTarget:
		b.serviceOnly++
	default:
		b.joint++
	}
}

func (b *breakdown) report(t *testing.T, d int, scope string, id int) {
	r, err := q.RTT(b.ordered)
	if err != nil {
		t.Fatal(err)
	}
	s, err := q.RTT(b.service)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ATTR dir=%d scope=%s id=%d waitOnly=%d serviceOnly=%d both=%d joint=%d orderOnly=%d held=%d maxWait=%d maxHold=%d ordered=%+v issued=%+v",
		d, scope, id+1, b.waitOnly, b.serviceOnly, b.both, b.joint, b.orderOnly, b.held, b.maxWait, b.maxHold, r, s)
}

func (w writeTrial) explain(t *testing.T, d int, issued []dispatch, ends []time.Duration, confirmed [paths][]time.Duration) {
	if w.unit != block || len(issued) != len(ends) || len(ends) != int(load/w.period)*paths {
		t.Fatal("expected all whole writes")
	}
	var last [paths]time.Duration
	var writers, streams [paths]breakdown
	for i, a := range issued {
		ready, stream := w.ready(i), i%paths
		if a.path < 0 || a.path >= paths || a.at < ready || ends[i] <= a.at || (i > 0 && a.at < issued[i-1].at) {
			t.Fatal("invalid grant or receipt", d, i)
		}
		last[stream] = max(last[stream], ends[i])
		wait, service, hold := a.at-ready, ends[i]-a.at, last[stream]-ends[i]
		writers[a.path].record(wait, service, hold)
		streams[stream].record(wait, service, hold)
	}
	for p := range writers {
		// Match actual measured service for every physical writer. Preserve
		// the independent completion series and its original receipt order.
		expected := slices.Clone(confirmed[p])
		slices.Sort(expected)
		slices.Sort(writers[p].service)
		if !slices.Equal(expected, writers[p].service) {
			t.Fatal("writer service mismatch", d, p)
		}
		writers[p].report(t, d, "writer", p)
		streams[p].report(t, d, "stream", p)
	}
}

func TestAttributionBoundaries(t *testing.T) {
	const limit, ns = homeTarget, time.Nanosecond
	var b breakdown
	b.record(0, limit, 0)
	b.record(0, limit-ns, ns)
	b.record(ns, limit, 0)
	b.record(limit, ns, 0)
	b.record(limit+ns, ns, 0)
	b.record(0, limit+ns, 0)
	b.record(limit+ns, limit+ns, ns)
	b.record(0, limit, ns)
	if len(b.ordered) != 8 || b.waitOnly != 1 || b.serviceOnly != 1 || b.both != 1 || b.joint != 2 ||
		b.orderOnly != 1 || b.held != 3 || b.maxWait != limit+ns || b.maxHold != ns {
		t.Fatal("threshold or overlap", b)
	}
}
