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

func TestHomeRampUnderUnevenReceipts(t *testing.T) {
	// Receiver is sustaining 80% of the cap in two independent intervals.
	// Only promote the pacing rate. The flight must still reflect deliveries.
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 12.8e6, base: 70 * time.Millisecond,
		saturatedBase: 150 * time.Millisecond, bulkRTT: 175 * time.Millisecond,
		controlBase: 65 * time.Millisecond, controlRTT: 85 * time.Millisecond,
		acked: 3_200_000, rateSampleMax: 12.8e6}
	observe := func(w *deliveryWindow, at time.Time) {
		w.start = at.Add(-250 * time.Millisecond)
		w.controlAt = at.Add(-time.Millisecond)
		w.bulkSampleAt = at
		w.observeHomeRate(w.bulkRTT, at)
	}
	for name, degrade := range map[string]func(*deliveryWindow){
		"stale peak": func(d *deliveryWindow) { d.acked = 100000 },
		"send clock": func(d *deliveryWindow) { d.rateSampleMax = 2e6 },
		"guard":      func(d *deliveryWindow) { d.pacer.guarded = true },
		"control":    func(d *deliveryWindow) { d.controlRTT = 101 * time.Millisecond },
		"data":       func(d *deliveryWindow) { d.bulkRTT = 201 * time.Millisecond },
	} {
		t.Run(name, func(t *testing.T) {
			for _, first := range []bool{false, true} {
				a, b := w, w
				if first {
					degrade(&a)
				} else {
					degrade(&b)
				}
				observe(&a, now)
				b.homeProbe = a.homeProbe
				observe(&b, now.Add(250*time.Millisecond))
				if b.homeRateCeiling() != 16e6 {
					t.Fatal(b.homeRateCeiling())
				}
			}
		})
	}
	observe(&w, now)
	observe(&w, now.Add(250*time.Millisecond))
	if w.homeRateCeiling() != 26.4e6 || w.homeFlightCeiling() != 3_200_000 {
		t.Fatal(w.homeRateCeiling(), w.homeFlightCeiling())
	}
}

func TestHomeControlVarianceRequiresCurrentDelivery(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 16e6, base: 65 * time.Millisecond,
		saturatedBase: 150 * time.Millisecond, bulkRTT: 205 * time.Millisecond,
		controlBase: 50 * time.Millisecond, controlRTT: 105 * time.Millisecond,
		acked: 4_000_000, rateSampleMax: 16e6}
	observe := func(w *deliveryWindow, at time.Time) {
		w.start = at.Add(-250 * time.Millisecond)
		w.controlAt = at.Add(-time.Millisecond)
		w.bulkSampleAt = at
		w.observeHomeRate(w.bulkRTT, at)
	}
	for key, change := range map[string]func(*deliveryWindow){
		"stale peak": func(d *deliveryWindow) { d.acked = 150000 },
		"send clock": func(d *deliveryWindow) { d.rateSampleMax = 2e6 },
		"control":    func(d *deliveryWindow) { d.controlRTT = 111 * time.Millisecond },
		"relative":   func(d *deliveryWindow) { d.controlBase = 35 * time.Millisecond },
		"data":       func(d *deliveryWindow) { d.bulkRTT = 226 * time.Millisecond },
		"guard":      func(d *deliveryWindow) { d.pacer.guarded = true },
	} {
		t.Run(key, func(t *testing.T) {
			d := w
			observe(&d, now)
			change(&d)
			observe(&d, now.Add(250*time.Millisecond))
			if d.homeRateCeiling() != 16e6 {
				t.Fatal(d.homeRateCeiling())
			}
		})
	}
	observe(&w, now)
	observe(&w, now.Add(250*time.Millisecond))
	if w.homeRateCeiling() != 24e6 || w.homeFlightCeiling() != 4_000_000 {
		t.Fatal(w.homeRateCeiling(), w.homeFlightCeiling())
	}
}

func TestHomeLoadedProbeNeedsTwoFundedRounds(t *testing.T) {
	now := time.Unix(100, 0)
	window := func() deliveryWindow {
		return deliveryWindow{adaptive: true, rate: 16e6, base: 70 * time.Millisecond,
			saturatedBase: 150 * time.Millisecond, bulkRTT: 220 * time.Millisecond,
			controlRTT: 105 * time.Millisecond, controlBase: 80 * time.Millisecond,
			bulkFlight: 2 << 20, acked: 4_000_000, rateSampleMax: 16e6}
	}
	round := func(w *deliveryWindow, at time.Time, degrade func(*deliveryWindow)) {
		w.start = at.Add(-250 * time.Millisecond)
		w.controlAt = w.start.Add(-20 * time.Millisecond)
		w.bulkSampleAt = at
		if degrade != nil {
			degrade(w)
		}
		w.observeHomeRate(w.bulkRTT, at)
	}
	for name, degrade := range map[string]func(*deliveryWindow){
		"stale peak":    func(w *deliveryWindow) { w.acked = 150000 },
		"send clock":    func(w *deliveryWindow) { w.rateSampleMax = 12e6 },
		"small flight":  func(w *deliveryWindow) { w.bulkFlight = 512 << 10 },
		"control":       func(w *deliveryWindow) { w.controlRTT = 121 * time.Millisecond },
		"data":          func(w *deliveryWindow) { w.bulkRTT = 241 * time.Millisecond },
		"guard":         func(w *deliveryWindow) { w.pacer.guarded = true },
		"stale control": func(w *deliveryWindow) { w.controlAt = w.start.Add(-101 * time.Millisecond) },
		"healthy":       nil,
	} {
		t.Run(name, func(t *testing.T) {
			for _, first := range []bool{false, true} {
				a, b := window(), window()
				d1, d2 := degrade, (func(*deliveryWindow))(nil)
				if !first {
					d1, d2 = d2, d1
				}
				round(&a, now, d1)
				if a.homeRateCeiling() != 16e6 {
					t.Fatal("unconfirmed step")
				}
				b.homeProbe = a.homeProbe
				round(&b, now.Add(250*time.Millisecond), d2)
				if (b.homeRateCeiling() == 26.4e6) != (degrade == nil) {
					t.Fatalf("gain %.1f", b.homeRateCeiling())
				}
			}
		})
	}
}
