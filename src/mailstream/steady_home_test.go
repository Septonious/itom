package mailstream

import (
	"testing"
	"time"
)

func TestHomeStepUnderUnevenReceipts(t *testing.T) {
	// RC8 server saw ~19 MB/s at a 20 MB/s step with 250 ms full
	// rounds, then a short rate dip could strand the next pacing step.
	w := deliveryWindow{adaptive: true, limited: true, rate: 19e6, base: 143 * time.Millisecond,
		saturatedBase: 250 * time.Millisecond, controlBase: 129 * time.Millisecond,
		bulkRTT: 342 * time.Millisecond, controlRTT: 165 * time.Millisecond, acked: 4_750_000, rateSampleMax: 19e6}
	w.homeProbe.ceiling = 25e6
	now := time.Unix(100, 0)
	observe := func(d *deliveryWindow, at time.Time, change func(*deliveryWindow)) {
		d.start = at.Add(-250 * time.Millisecond)
		d.bulkSampleAt = at
		d.controlAt = at.Add(-time.Millisecond)
		if change != nil {
			change(d)
		}
		d.observeHomeRate(d.bulkRTT, at)
	}
	for name, change := range map[string]func(*deliveryWindow){
		"stale peak":       func(d *deliveryWindow) { d.acked = 150000 },
		"compressed":       func(d *deliveryWindow) { d.rateSampleMax = 1e6 },
		"inflated DATA":    func(d *deliveryWindow) { d.bulkRTT = 360 * time.Millisecond },
		"inflated CONTROL": func(d *deliveryWindow) { d.controlRTT = 185 * time.Millisecond },
		"guard":            func(d *deliveryWindow) { d.pacer.guarded = true },
		"old control":      func(d *deliveryWindow) { d.controlAt = d.start.Add(-time.Millisecond) },
		"old bulk":         func(d *deliveryWindow) { d.bulkSampleAt = d.start },
		"spare window":     func(d *deliveryWindow) { d.limited = false },
	} {
		t.Run(name, func(t *testing.T) {
			for _, first := range []bool{false, true} {
				a, b := w, w
				one, two := change, change
				if first {
					two = nil
				} else {
					one = nil
				}
				observe(&a, now, one)
				b.homeProbe = a.homeProbe
				observe(&b, now.Add(250*time.Millisecond), two)
				if b.homeRateCeiling() > 25e6 {
					t.Fatal("unconfirmed pacing increase")
				}
			}
		})
	}
	observe(&w, now, nil)
	if w.homeRateCeiling() != 25e6 {
		t.Fatal("one observation")
	}
	observe(&w, now.Add(250*time.Millisecond), nil)
	if w.homeRateCeiling() != 31.25e6 || w.homeFlightCeiling() != 6650000 {
		t.Fatal(w.homeRateCeiling(), w.homeFlightCeiling())
	}
}

// Reconstruct a pair of limited 128 Mbps intervals from the second
// RC15 download. Model both clocks explicitly, as the trace only has
// their rolling peak. 186 ms CONTROL exceeded the old 183 ms band.
func TestHomeStepLimitedFirstRung(t *testing.T) {
	const ms = time.Millisecond
	now := time.Unix(100, 0)
	trial := func(change func(*deliveryWindow)) float64 {
		w := deliveryWindow{adaptive: true, limited: true, rate: 14.8e6, base: 159 * ms,
			saturatedBase: 225 * ms, controlBase: 122 * ms, bulkRTT: 303 * ms,
			controlRTT: 186 * ms, acked: 3_500_000, rateSampleMax: 14e6}
		w.homeProbe.ceiling = 16e6
		change(&w)
		for i := 0; i < 2; i++ {
			at := now.Add(time.Duration(i) * 250 * ms)
			w.start = at.Add(-250 * ms)
			w.bulkSampleAt = at
			w.controlAt = at.Add(-ms)
			w.observeHomeRate(w.bulkRTT, at)
			if i == 0 && w.homeRateCeiling() != 16e6 {
				t.Fatal("unconfirmed step")
			}
		}
		return w.homeRateCeiling()
	}
	if got := trial(func(*deliveryWindow) {}); got != 20e6 {
		t.Errorf("first step %v, want 20 MB/s", got)
	}
	for name, change := range map[string]func(*deliveryWindow){
		"no pressure":         func(w *deliveryWindow) { w.limited = false },
		"low current send":    func(w *deliveryWindow) { w.rateSampleMax = 12e6 },
		"low current receive": func(w *deliveryWindow) { w.acked = 3_000_000 },
		"slow data":           func(w *deliveryWindow) { w.bulkRTT = 326 * ms },
		"slow control":        func(w *deliveryWindow) { w.controlRTT = 198 * ms },
		"guarded":             func(w *deliveryWindow) { w.pacer.guarded = true },
		"recovery":            func(w *deliveryWindow) { w.queueGuardUntil = now.Add(time.Second) },
	} {
		if trial(change) != 16e6 {
			t.Error(name)
		}
	}
}
