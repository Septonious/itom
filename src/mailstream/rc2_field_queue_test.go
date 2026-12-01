package mailstream

import (
	"testing"
	"time"
)

// Ingress 19:05:37 UTC: 214 ms interactive receipt, 554 ms smoothed
// bulk receipt, 157/275 ms baseline, 12.45 MB in flight, 27.78 MB
// allowance. RC2's 750 ms trigger ignored this shared-queue signal.
func TestRC2FieldQueueReplayGuardsMeasuredDesktopFlight(t *testing.T) {
	now := time.Unix(1000, 0)
	w := deliveryWindow{adaptive: true, controlBase: 115 * time.Millisecond, base: 157 * time.Millisecond, saturatedBase: 275 * time.Millisecond, bulkRTT: 554 * time.Millisecond, rate: 26459053, limit: 27782006, flight: 12445517, bulkFlight: 12445517, last: now}
	w.observeInteractive(214*time.Millisecond, now)
	if !w.pacer.guarded || !now.Before(w.controlSlowUntil) || w.allowance() >= 27782006 {
		t.Fatalf("field queue ignored: guarded=%v allowance=%d", w.pacer.guarded, w.allowance())
	}
	if w.allowance() < int(w.rate*(275*time.Millisecond).Seconds()) {
		t.Fatal("congestion correction discarded measured BDP")
	}
	if w.pacingRate(now) > w.rate {
		t.Fatal("guarded pacing grows the congested queue")
	}
}

func TestRC2FieldQueueReplayDoesNotThrottleIdleOrIsolatedControlTail(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, tc := range []struct {
		name   string
		flight int
		bulk   time.Duration
	}{{"idle", 0, 554 * time.Millisecond}, {"control-only", 12445517, 300 * time.Millisecond}} {
		t.Run(tc.name, func(t *testing.T) {
			w := deliveryWindow{adaptive: true, controlBase: 115 * time.Millisecond, base: 157 * time.Millisecond, saturatedBase: 275 * time.Millisecond, bulkRTT: tc.bulk, rate: 26459053, limit: 27782006, flight: tc.flight, bulkFlight: tc.flight, last: now}
			w.observeInteractive(214*time.Millisecond, now)
			if w.pacer.guarded || now.Before(w.controlSlowUntil) || w.allowance() != 27782006 {
				t.Fatal("unrelated tail was treated as bulk congestion")
			}
		})
	}
}
