package mailstream

import (
	"testing"
	"time"
)

// RC22 home, server snapshots at +29.39 ... +43.38 s from first
// client runtime. Replay observed controller inputs, not invented packets.
// The active brake and guarded bit are conditions, not inferred from the
// last control sample (which may already have returned to normal).
func TestRC22HomeControllerSnapshots(t *testing.T) {
	now := time.Unix(100, 0)
	var last uint64
	for _, q := range []struct {
		rate, round, saturated, control, limit int
		deferrals                              uint64
	}{
		{1163391, 797, 650, 260, 872543, 164},
		{773086, 696, 525, 340, 579814, 337},
		{634813, 575, 475, 379, 524288, 659},
		{736298, 626, 475, 209, 552224, 914},
		{816914, 499, 475, 815, 612685, 1237},
		{515041, 962, 475, 667, 524288, 1618},
		{607271, 593, 475, 189, 524288, 2090},
		{449465, 507, 475, 325, 524288, 2576},
	} {
		w := deliveryWindow{adaptive: true, rate: float64(q.rate), base: 179 * time.Millisecond, limit: 8 << 20,
			saturatedBase: time.Duration(q.saturated) * time.Millisecond, bulkRTT: time.Duration(q.round) * time.Millisecond,
			bulkFlight: initialDeliveryWindow, controlBase: 137 * time.Millisecond, controlRTT: time.Duration(q.control) * time.Millisecond,
			controlSlowUntil: now.Add(time.Second), pacer: bulkPacer{guarded: true, deferrals: q.deferrals}}
		// Field rates are truncated to integer bytes/s.
		if q.deferrals <= last || w.pacingRate(now) != w.rate || w.deliveryHorizon(now) != 750*time.Millisecond ||
			w.allowanceAt(now) > q.limit || w.allowanceAt(now) < q.limit-1 {
			t.Fatalf("snapshot %+v pace=%g allowance=%d", q, w.pacingRate(now), w.allowanceAt(now))
		}
		last = q.deferrals
		now = now.Add(2 * time.Second)
	}
}

// A near-6 Mbps delivery clock, a 475 ms body round and an isolated
// 815 ms control tail. Drive the real send, mark, receipt and rate clocks.
func TestControlBrakeRecovery(t *testing.T) {
	for _, name := range []string{"paced", "window", "idle", "compressed", "late", "shared", "severe", "repeat", "slow", "stale", "epoch", "duplicate", "rising", "unmarked"} {
		t.Run(name, func(t *testing.T) {
			const ms = time.Millisecond
			at := time.Unix(100, 0)
			w := deliveryWindow{adaptive: true, rate: 736298, ratePeak: 736298, ratePeakAt: at,
				start: at, last: at.Add(-ms), base: 179 * ms, bulkRTT: 499 * ms, saturatedBase: 475 * ms,
				limit: 552224, controlBase: 137 * ms, pacer: bulkPacer{guarded: true, deferrals: 914}}
			var marks [10]deliveryMark
			for i := range 5 {
				marks[i] = w.sent(maxPayload, at.Add(time.Duration(i-5)*80*ms), true)
			}
			if name == "severe" {
				w.observeInteractive(2*time.Second, at.Add(-10*ms))
			}
			w.observeInteractive(815*ms, at)
			if w.pacingRate(at) != 736298 || w.deliveryHorizon(at) != 750*ms {
				t.Fatal("no immediate hold")
			}
			for i := range 8 {
				when := at.Add(time.Duration(75+80*i) * ms)
				if name == "window" {
					w.limited = true
				} else if name != "idle" {
					w.pacer.deferrals++
				}
				sample := 475 * ms
				if name == "slow" {
					sample = 920 * ms
				}
				m := marks[i]
				if name == "compressed" {
					m.deliveredAt = when.Add(-4 * time.Second)
				}
				if name == "unmarked" {
					w.delivered(maxPayload, sample, when, true)
				} else {
					w.delivered(maxPayload, sample, when, true, m)
				}
				if i < 5 {
					marks[i+5] = w.sent(maxPayload, when.Add(5*ms), true)
				}
			}
			first := at.Add(670 * ms)
			if name == "stale" {
				first = at.Add(1500 * ms)
			}
			if name == "shared" {
				w.queueGuardUntil = at.Add(3 * time.Second)
			}
			if name == "epoch" {
				w.bulkFlight = 0
				w.last = at.Add(-4 * time.Second)
				w.sent(maxPayload, first, true)
			}
			w.observeInteractive(160*ms, first)
			if name == "repeat" {
				w.observeInteractive(815*ms, first.Add(50*ms))
			}
			if name == "late" {
				w.observeInteractive(410*ms, first.Add(50*ms))
			}
			if name == "rising" {
				w.delivered(maxPayload, 900*ms, first.Add(70*ms), true, marks[8])
			}
			second := first.Add(160 * ms)
			if name == "duplicate" {
				second = first
			}
			before := w.limit
			w.observeInteractive(164*ms, second)
			want := name == "paced" || name == "window"
			if (w.receiptRecoveryProbes == 1) != want || !second.Before(w.controlSlowUntil) || w.limit != before || !w.pacer.guarded {
				t.Fatalf("want probe=%v count=%d rate=%g bulk=%v recovery=%+v", want, w.receiptRecoveryProbes, w.rate, w.bulkRTT, w.recovery)
			}
			if want && (w.pacingRate(second) <= w.rate || w.pacingRate(second) > 1.05*w.rate) {
				t.Fatal("discovery gain", w.pacingRate(second))
			}
			if want {
				w.observeInteractive(420*ms, second.Add(50*ms))
				w.observeInteractive(150*ms, second.Add(150*ms))
				w.observeInteractive(150*ms, second.Add(350*ms))
				if got := w.pacingRate(second.Add(350 * ms)); got != w.rate || w.receiptRecoveryProbes != 1 {
					t.Fatal("restarted a revoked trial", got)
				}
			}
		})
	}
}
