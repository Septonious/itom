package mailstream

import (
	"testing"
	"time"
)

// Snapshot-driven controller checks, not a reconstruction of packet ordering.
func TestRC21FieldInitialDiscovery(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 2846344, saturatedBase: 300 * time.Millisecond, base: 200 * time.Millisecond, bulkRTT: 267 * time.Millisecond, controlBase: 124 * time.Millisecond, controlRTT: 166 * time.Millisecond, controlAt: now, last: now, bulkSampleAt: now, bulkFlight: initialDeliveryWindow}
	if got := w.pacingRate(now); got != w.rate*1.20 {
		t.Fatalf("initial measured discovery not paced: %g", got)
	}
	w.controlAt = now.Add(-time.Second)
	if w.pacingRate(now) != 0 {
		t.Fatal("stale control enabled early pacing")
	}
	w.controlAt = now
	w.rate = 875000
	if w.pacingRate(now) != 0 {
		t.Fatal("7 Mbps link changed cold pacing")
	}
	w.rate = 2846344
	w.controlRTT = 300 * time.Millisecond
	if w.pacingRate(now) != 0 {
		t.Fatal("inflated control treated as healthy discovery")
	}
}

func TestRC21FieldDualInflationGain(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 8_000_000, saturatedBase: 250 * time.Millisecond, base: 200 * time.Millisecond, bulkRTT: 350 * time.Millisecond, controlBase: 124 * time.Millisecond, controlRTT: 190 * time.Millisecond, controlAt: now, last: now, bulkSampleAt: now, bulkFlight: initialDeliveryWindow}
	if w.discoveryGain(now, 1.30) != 1.05 {
		t.Fatal("dual inflation did not reduce probe gain")
	}
	w.bulkRTT = 270 * time.Millisecond
	if w.discoveryGain(now, 1.30) != 1.30 {
		t.Fatal("control-only inflation limited healthy DATA")
	}
	w.bulkRTT = 350 * time.Millisecond
	w.controlRTT = 140 * time.Millisecond
	if w.discoveryGain(now, 1.30) != 1.30 {
		t.Fatal("DATA-only inflation limited healthy control")
	}
	w.controlRTT = 190 * time.Millisecond
	if w.discoveryGain(now.Add(time.Second), 1.30) != 1.30 {
		t.Fatal("stale evidence reduced gain")
	}
	// RC19 upload snapshot: client delivery 30.88 MB/s, full round 225 ms,
	// bulk 290 ms, CONTROL 242 ms / baseline 123 ms. No shared guard.
	w.rate = 30882279
	w.saturatedBase = 225 * time.Millisecond
	w.base = 200 * time.Millisecond
	w.bulkRTT = 290 * time.Millisecond
	w.controlBase = 123 * time.Millisecond
	w.controlRTT = 242 * time.Millisecond
	w.homeProbe.ceiling = 31250000
	if w.pacingRate(now) != 31250000 {
		t.Fatal("healthy RC19 upload cap changed")
	}
}
