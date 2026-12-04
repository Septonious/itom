package mailstream

import (
	"testing"
	"time"
)

func TestField4HomeUploadQueueDrainsAndRecovers(t *testing.T) {
	collapse := time.Unix(100, 0)
	w := deliveryWindow{
		boundedHomePacing:   true,
		bulkFlight:          8_372_397,
		rate:                26_519_286,
		last:                collapse,
		bulkRTT:             246 * time.Millisecond,
		saturatedBase:       225 * time.Millisecond,
		controlBase:         133 * time.Millisecond,
		homeLastFastReceipt: collapse.Add(-2 * time.Second),
	}
	w.observeInteractive(243*time.Millisecond, collapse)
	if got := w.allowanceAt(collapse); got != desktopDeliveryWindow {
		t.Fatalf("healthy upload lost flight: %d bytes", got)
	}
	// Field 4's upload speed fell while flight stayed near 8 MiB.
	w.rate, w.bulkRTT = 3_018_688, 970*time.Millisecond
	w.observeInteractive(931*time.Millisecond, collapse)
	if got := w.allowanceAt(collapse); got != 2<<20 || got >= w.bulkFlight || w.homeQueueLimits != 1 {
		t.Fatalf("upload accepted more work against delayed receipts: allowance=%d flight=%d limits=%d", got, w.bulkFlight, w.homeQueueLimits)
	}
	if got := w.pacingRate(collapse); got != desktopPacingRate {
		t.Fatalf("queue drain changed the healthy-path rate: %.0f", got)
	}
	if got := w.allowanceAt(collapse.Add(500 * time.Millisecond)); got != 2<<20 {
		t.Fatalf("flight grew before the drain interval ended: %d", got)
	}
	w.observeInteractive(800*time.Millisecond, collapse.Add(100*time.Millisecond))
	if got := w.homeDrainProbeUntil; !got.Equal(collapse.Add(6 * time.Second)) {
		t.Fatalf("consecutive delayed receipts extended the desktop-only trial: %v", got)
	}
	recovery := collapse.Add(1750 * time.Millisecond)
	if got := w.allowanceAt(recovery); got <= 2<<20 || got >= 4<<20 {
		t.Fatalf("unexpected recovery allowance after held drain: %d", got)
	}
	if got := w.allowanceAt(recovery.Add(3 * time.Second)); got != desktopDeliveryWindow {
		t.Fatalf("desktop flight did not recover: %d", got)
	}
}

func TestField4HomeQueueRequiresBothDelaySignalsAndCurrentFlight(t *testing.T) {
	for _, test := range []struct {
		name        string
		flight      int
		bulk, probe time.Duration
		lastAge     time.Duration
	}{
		{"control spike only", 7 << 20, 220 * time.Millisecond, 931 * time.Millisecond, 0},
		{"DATA spike only", 7 << 20, 970 * time.Millisecond, 190 * time.Millisecond, 0},
		{"light burst", 192 << 10, 970 * time.Millisecond, 931 * time.Millisecond, 0},
		{"stale outbound DATA", 7 << 20, 970 * time.Millisecond, 931 * time.Millisecond, time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			now := time.Unix(101, 0)
			w := deliveryWindow{
				boundedHomePacing: true, bulkFlight: test.flight, rate: 26_519_286,
				bulkRTT: test.bulk, saturatedBase: 225 * time.Millisecond, controlBase: 133 * time.Millisecond,
				last: now.Add(-test.lastAge),
			}
			w.observeInteractive(test.probe, now)
			if got := w.allowanceAt(now); got != desktopDeliveryWindow || w.homeQueueLimits != 0 {
				t.Fatalf("isolated timing event reduced the desktop flight: %d bytes", got)
			}
		})
	}
}

func TestField4HomeDrainLeavesBearerFallbackAvailable(t *testing.T) {
	for _, localUpload := range []bool{true, false} {
		s := &Session{
			changed: make(chan struct{}),
			delivery: deliveryWindow{
				boundedHomePacing:   true,
				homeDrainProbeUntil: time.Now().Add(6 * time.Second),
			},
		}
		if localUpload {
			s.delivery.bulkFlight = 3 << 20
		} else {
			s.receiveBuffered.Store(3 << 20)
		}
		for range 3 {
			s.ObserveApplicationRTT(450 * time.Millisecond)
		}
		if s.delivery.mobile.enabled == localUpload {
			t.Fatalf("receiver and sender shared a desktop drain decision: local upload=%t mobile=%t", localUpload, s.delivery.mobile.enabled)
		}
		if localUpload {
			s.delivery.homeDrainProbeUntil = time.Now().Add(-time.Millisecond)
			for range 3 {
				s.ObserveApplicationRTT(450 * time.Millisecond)
			}
			if !s.delivery.mobile.enabled {
				t.Fatal("persistent delay could not trigger fallback after the desktop drain interval")
			}
		}
	}
}
