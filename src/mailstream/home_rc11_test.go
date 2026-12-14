package mailstream

import (
	"testing"
	"time"
)

// At 32.30 s of the first RC11 download the pre-guard allowance exceeded
// one second of delivery. Replay the snapshot with both samples current.
// Their exact ages were unavailable on RC11.
func TestHomeRC11EarlyPressure(t *testing.T) {
	const ms = time.Millisecond
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 10430741, limit: 11639791, bulkFlight: 3900000, flight: 3900000,
		base: 154 * ms, saturatedBase: 275 * ms, bulkRTT: 311075 * time.Microsecond,
		controlBase: 123246 * time.Microsecond, controlRTT: 314358 * time.Microsecond,
		last: now, controlAt: now, bulkSampleAt: now}
	before := w
	if got := w.publicationAllowanceAt(now); got != int(w.rate*.425) || w != before {
		t.Fatalf("temporary publication cap %d, want %d with debt unchanged", got, int(w.rate*.425))
	}
	for name, change := range map[string]func(*deliveryWindow){
		"one clock":           func(x *deliveryWindow) { x.controlRTT = 140 * ms },
		"quiet data":          func(x *deliveryWindow) { x.bulkRTT = 290 * ms },
		"stale DATA":          func(x *deliveryWindow) { x.bulkSampleAt = now.Add(-time.Second) },
		"stale CONTROL":       func(x *deliveryWindow) { x.controlAt = now.Add(-time.Second) },
		"slower bearer":       func(x *deliveryWindow) { x.rate = 2_500_000 },
		"no saturated sample": func(x *deliveryWindow) { x.saturatedBase = 0 },
		"no floor":            func(x *deliveryWindow) { x.controlBase = 0 },
		"smaller grant":       func(x *deliveryWindow) { x.limit = 2_000_000 },
	} {
		x := w
		change(&x)
		if x.publicationAllowanceAt(now) != x.limit {
			t.Error(name)
		}
	}
	w.bulkRTT = 430 * ms
	if got := w.publicationAllowanceAt(now); got != int(w.rate*w.queueHorizon().Seconds()) {
		t.Fatalf("stronger pressure cap changed to %d", got)
	}
}

// Reconstruct the two pacing-limited intervals at 134.50 and 134.75 s.
// Supply a current marked DATA sample and a conservative send clock as
// explicit assumptions. RC11 did not record per-interval send clocks.
func TestHomeRC11PacingLimitedFirstStep(t *testing.T) {
	now := time.Unix(100, 0)
	trial := func(change func(*deliveryWindow), alter int) deliveryWindow {
		w := deliveryWindow{adaptive: true, base: 157 * time.Millisecond, saturatedBase: 300 * time.Millisecond, controlBase: 115765 * time.Microsecond, limit: 14 << 20}
		w.homeProbe.ceiling = 16e6
		for i, s := range []struct {
			control, bulk, delivered int
			rate                     float64
		}{{185688, 258184, 3666880, 16589490}, {162358, 270215, 4190720, 17413896}} {
			at := now.Add(time.Duration(i) * 250 * time.Millisecond)
			w.start = at.Add(-250 * time.Millisecond)
			w.controlAt = at.Add(-time.Millisecond)
			w.bulkSampleAt = at
			w.controlRTT = time.Duration(s.control) * time.Microsecond
			w.bulkRTT = time.Duration(s.bulk) * time.Microsecond
			w.rate = s.rate
			w.rateSampleMax = 15e6
			w.acked = s.delivered
			w.pacer.deferrals += 100
			if i == alter {
				change(&w)
			}
			w.observeHomeRate(w.bulkRTT, at)
			if i == 0 && w.homeRateCeiling() != 16e6 {
				t.Fatal("one observation raised pacing")
			}
		}
		return w
	}
	w := trial(nil, -1)
	if w.homeRateCeiling() != 20e6 || w.homeProbe.raises != 1 || w.homeFlightCeiling() != int(w.rate*.4) {
		t.Fatalf("expected ordinary first step, got %v", w.homeProbe)
	}
	for name, change := range map[string]func(*deliveryWindow){
		"no pacing pressure": func(w *deliveryWindow) { w.pacer.deferrals = 0 },
		"weak delivery":      func(w *deliveryWindow) { w.acked = 2_000_000 },
		"compressed":         func(w *deliveryWindow) { w.rateSampleMax = 1e6 },
		"control rising":     func(w *deliveryWindow) { w.controlRTT = 205 * time.Millisecond },
		"data rising":        func(w *deliveryWindow) { w.bulkRTT = 320 * time.Millisecond },
		"old control":        func(w *deliveryWindow) { w.controlAt = w.start.Add(-time.Millisecond) },
		"old data":           func(w *deliveryWindow) { w.bulkSampleAt = w.start },
		"guarded":            func(w *deliveryWindow) { w.pacer.guarded = true },
		"cooldown":           func(w *deliveryWindow) { w.queueGuardUntil = now.Add(time.Second) },
	} {
		x := trial(change, 0)
		if x.homeRateCeiling() != 16e6 {
			t.Error(name)
		}
	}
}
