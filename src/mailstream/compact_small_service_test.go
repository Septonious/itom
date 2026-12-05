package mailstream

import (
	"testing"
	"time"
)

func TestRC3SmallServiceIndependentOfLogicalReceipt(t *testing.T) {
	var l compactIOLane
	now := time.Now()
	sample := func(at time.Time, delay time.Duration, pipe uint64, ok bool) {
		l.observeSmallService(compactAppendTiming{literalEnd: at.Add(-delay), tagEnd: at, tagOK: ok, pipe: pipe})
	}
	sample(now, 60*time.Millisecond, 1, true)
	if cost, ok := l.smallServiceCost(now); !ok || cost != 60*time.Millisecond {
		t.Fatal(cost, ok)
	}
	sample(now.Add(time.Millisecond), 140*time.Millisecond, 1, true)
	if cost, ok := l.smallServiceCost(now.Add(time.Second)); !ok || cost != 90*time.Millisecond {
		t.Fatal(cost, ok)
	}
	sample(now.Add(2*time.Millisecond), time.Second, 1, false)
	if l.smallServiceMean != 80*time.Millisecond || l.receiptRTT != 0 || l.delivered != 0 || l.independentPublication() {
		t.Fatal("physical evidence changed logical receipt")
	}
	sample(now.Add(-time.Millisecond), time.Second, 1, true)
	if l.smallServiceMean != 80*time.Millisecond {
		t.Fatal("stale completion changed score")
	}
	if _, ok := l.smallServiceCost(now.Add(11 * time.Second)); ok {
		t.Fatal("stale estimate")
	}
	sample(now.Add(12*time.Second), 40*time.Millisecond, 2, true)
	if cost, ok := l.smallServiceCost(now.Add(12 * time.Second)); !ok || cost != 40*time.Millisecond {
		t.Fatal("generation failed to reset", cost, ok)
	}
}
