package mailstream

import (
	"encoding/json"
	"sync"
	"testing"
	"time"
)

func TestRC5CompactTraceConcurrentHistogram(t *testing.T) {
	var s compactTraceStat
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				s.observe(25*time.Millisecond, 100, 1, false)
			}
		})
	}
	wg.Wait()
	v := s.snapshot()
	if v.Count != 8000 || v.Bytes != 800000 || v.Items != 8000 || v.TotalUS != 200000000 || v.MaxUS != 25000 || v.Histogram[4] != 8000 || v.Failures != 0 {
		t.Fatalf("bad cumulative trace: %+v", v)
	}
}
func TestRC5CompactTraceBoundedRing(t *testing.T) {
	var r compactTraceRing
	for i := range 300 {
		r.add(CompactTraceEvent{ID: uint64(i), Stage: "probe_requested"})
	}
	got := r.snapshot()
	if len(got) != 256 || got[0].Index != 45 || got[255].Index != 300 {
		t.Fatal("ring size/order")
	}
	r.add(CompactTraceEvent{ID: 301})
	if got[0].Index != 45 {
		t.Fatal("snapshot mutated")
	}
	if _, err := json.Marshal(got); err != nil {
		t.Fatal(err)
	}
}
