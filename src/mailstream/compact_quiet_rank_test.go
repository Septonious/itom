package mailstream

import (
	"testing"
	"time"
)

func TestRC3QuietRankingPolicy(t *testing.T) {
	now := time.Now()
	l := &compactApplicationLink{io: &compactSessionIO{tuning: compactTuning{quietInteractiveRanking: true}}}
	w := compactApplicationWork{class: compactEstablishedClass}
	if !l.quietInteractiveRank(w, now) {
		t.Fatal("quiet established not eligible")
	}
	for _, class := range []int{compactBulkClass, compactFeedbackClass, compactSetupClass, compactControlClass} {
		if l.quietInteractiveRank(compactApplicationWork{class: class}, now) {
			t.Fatalf("unexpected class %d", class)
		}
	}
	l.lastBulkActivity = now.Add(-time.Millisecond)
	if l.quietInteractiveRank(w, now) {
		t.Fatal("recent bulk eligible")
	}
	l.lastBulkActivity = now.Add(-2 * time.Second)
	l.bufferedBulk.Store(1)
	if l.quietInteractiveRank(w, now) {
		t.Fatal("queued bulk eligible")
	}
	l.bufferedBulk.Store(0)
	l.capacity.cellular = true
	if l.quietInteractiveRank(w, now) {
		t.Fatal("cellular eligible")
	}
	l.capacity.cellular = false
	l.io.tuning.quietInteractiveRanking = false
	if l.quietInteractiveRank(w, now) {
		t.Fatal("default off failed")
	}
}
func TestRC3QuietRankingFreshProbe(t *testing.T) {
	now := time.Now()
	l := compactIOLane{receiptRTT: 220 * time.Millisecond, probeRTT: 140 * time.Millisecond, probeAt: now.Add(-time.Second)}
	if quietPathRTT(&l, now) != 140*time.Millisecond {
		t.Fatal("fresh probe ignored")
	}
	l.probeAt = now.Add(-11 * time.Second)
	if quietPathRTT(&l, now) != 220*time.Millisecond {
		t.Fatal("stale probe used")
	}
	l.receiptRTT = 0
	if quietPathRTT(&l, now) != 200*time.Millisecond {
		t.Fatal("unknown path prior")
	}
}
