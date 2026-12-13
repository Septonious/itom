package mailstream

import (
	"testing"
	"time"
)

func TestHomeRampNeedsTwoCurrentRateIntervals(t *testing.T) {
	now := time.Unix(100, 0)
	window := func() deliveryWindow {
		return deliveryWindow{adaptive: true, rate: 16e6, base: 70 * time.Millisecond,
			saturatedBase: 175 * time.Millisecond, bulkRTT: 220 * time.Millisecond,
			controlRTT: 80 * time.Millisecond, controlBase: 65 * time.Millisecond,
			acked: 4_000_000, rateSampleMax: 16e6}
	}
	observe := func(w *deliveryWindow, at time.Time) {
		w.start = at.Add(-250 * time.Millisecond)
		w.controlAt = at.Add(-time.Millisecond)
		w.bulkSampleAt = at
		w.observeHomeRate(w.bulkRTT, at)
	}
	for name, degrade := range map[string]func(*deliveryWindow){
		"low delivery": func(w *deliveryWindow) { w.acked = 400_000 },
		"compressed":   func(w *deliveryWindow) { w.rateSampleMax = 1e6 },
		"guarded":      func(w *deliveryWindow) { w.pacer.guarded = true },
		"long receipt": func(w *deliveryWindow) { w.bulkRTT = 280 * time.Millisecond },
		"high control": func(w *deliveryWindow) { w.controlBase = 105 * time.Millisecond; w.controlRTT = 135 * time.Millisecond },
	} {
		t.Run(name, func(t *testing.T) {
			for _, first := range []bool{true, false} {
				a, b := window(), window()
				if first {
					degrade(&a)
				} else {
					degrade(&b)
				}
				observe(&a, now)
				b.homeProbe = a.homeProbe
				observe(&b, now.Add(250*time.Millisecond))
				if b.homeRateCeiling() != 20e6 {
					t.Fatalf("expected ordinary bounded step, got %v", b.homeRateCeiling())
				}
			}
		})
	}
	for _, control := range []time.Duration{101 * time.Millisecond, 80 * time.Millisecond} {
		w := window()
		w.controlRTT = control
		if control <= 100*time.Millisecond {
			w.bulkRTT = w.saturatedBase + 51*time.Millisecond
		}
		observe(&w, now)
		observe(&w, now.Add(250*time.Millisecond))
		if w.homeRateCeiling() != 24e6 {
			t.Fatal("queue inflation received wider first step")
		}
	}
	w := window()
	observe(&w, now)
	if w.homeRateCeiling() != 16e6 {
		t.Fatal("unconfirmed rate increase")
	}
	observe(&w, now.Add(250*time.Millisecond))
	if w.homeRateCeiling() != 26.4e6 || w.homeFlightCeiling() != 4_400_000 {
		t.Fatal(w.homeRateCeiling(), w.homeFlightCeiling())
	}
	w.acked, w.rateSampleMax, w.rate = 6e6, 24e6, 24e6
	observe(&w, now.Add(500*time.Millisecond))
	observe(&w, now.Add(750*time.Millisecond))
	if w.homeRateCeiling() != 32e6 {
		t.Fatal(w.homeRateCeiling())
	}
	w.queueGuardUntil = now.Add(2 * time.Second)
	observe(&w, now.Add(1250*time.Millisecond))
	if w.homeRateCeiling() != 24e6 {
		t.Fatal("guard failed to cut rate")
	}
}
