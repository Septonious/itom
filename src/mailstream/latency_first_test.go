package mailstream

import (
	"testing"
	"time"
)

func TestLatencyFirstCapsFieldFlightAndPublication(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, latencyFirst: true, rate: 26459053, limit: 27782006, base: 157 * time.Millisecond, saturatedBase: 275 * time.Millisecond, controlBase: 115 * time.Millisecond, bulkRTT: 554 * time.Millisecond}
	if w.allowance() != latencyFirstMaxFlight || w.pacingRate(now) > latencyFirstMaxRate || w.pacingRate(now) <= 0 {
		t.Fatalf("unbounded desktop allowance or rate: %d %.0f", w.allowance(), w.pacingRate(now))
	}
	w.observeInteractive(214*time.Millisecond, now)
	if w.allowance() > latencyFirstMaxFlight {
		t.Fatal("feedback expanded flight beyond ceiling")
	}
	w.limit = initialDeliveryWindow
	if w.allowance() != initialDeliveryWindow {
		t.Fatal("cap inflated an unmeasured window")
	}
	var cold deliveryWindow
	cold.adaptive = true
	cold.latencyFirst = true
	if cold.pacingRate(now) != latencyFirstMaxRate || cold.allowance() != initialDeliveryWindow {
		t.Fatal("startup is not bounded")
	}
}

func TestLatencyFirstDoesNotOverrideCellularOrReference(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 30e6, limit: 20 << 20}
	if w.allowance() != 20<<20 || w.pacingRate(now) != 0 {
		t.Fatal("reference policy changed")
	}
	w.mobile.enabled = true
	a, r := w.allowance(), w.pacingRate(now)
	w.latencyFirst = true
	if a != w.allowance() || r != w.pacingRate(now) {
		t.Fatal("desktop cap changed mobile policy")
	}
}
