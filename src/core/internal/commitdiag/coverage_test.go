package commitdiag

import "testing"

func TestBoundedConcurrentTimeline(t *testing.T) {
	var tr Tracker
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		for i := range 200 {
			start := tr.Begin()
			tr.Finish(uint64(i+1), start, i%5 == 1)
		}
	}()
	for range 200 {
		if s := tr.Snapshot(); len(s.Slowest) > MaxEvents {
			t.Fatal(len(s.Slowest))
		}
	}
	<-joined
	s := tr.Snapshot()
	if len(s.Slowest) != MaxEvents || s.ActiveSinceNS != 0 {
		t.Fatal(s)
	}
	s.Slowest[0].Sequence = 0
	if tr.Snapshot().Slowest[0].Sequence == 0 {
		t.Fatal("shared snapshot storage")
	}
}
