package mailstream

import (
	"slices"
	"testing"
	"time"
)

// Repeated independent writer tails are a sensitivity assumption. The
// two-second snapshots do not record every intermediate CONTROL receipt.
// Compare the previous fixed hold with conditional release on the very same
// serialized FIFO and control clock, including an actual bandwidth cut.
func TestControlHoldOnChangingLink(t *testing.T) {
	type packet struct {
		mark deliveryMark
		at   time.Time
	}
	type metrics struct {
		mbps     float64
		releases uint64
		peak     int
		samples  []time.Duration
	}
	for _, tc := range []struct {
		name          string
		first, second int
	}{{"fast", 200, 200}, {"slow", 5, 5}, {"drop", 200, 5}, {"recover", 5, 200}} {
		cuts := []int{10000}
		if tc.first != tc.second {
			cuts = []int{8000, 9000, 10000, 11000, 12000, 13000}
		}
		for _, cut := range cuts {
			run := func(early bool) metrics {
				const ms = time.Millisecond
				at := time.Unix(100, 0)
				w := deliveryWindow{adaptive: true, rate: 816914, ratePeak: 816914, ratePeakAt: at,
					start: at, last: at.Add(-ms), base: 179 * ms, bulkRTT: 499 * ms, saturatedBase: 475 * ms,
					limit: 612685, controlBase: 137 * ms, pacer: bulkPacer{guarded: true}}
				var q []packet
				type echo struct{ start, due time.Time }
				var echoes []echo
				var m metrics
				next := at
				var bytes int
				for tick := 0; tick < 20000; tick++ {
					now := at.Add(time.Duration(tick) * ms)
					capacity := tc.first
					if tick >= cut {
						capacity = tc.second
					}
					for len(q) > 0 && !q[0].at.After(now) {
						p := q[0]
						q = q[1:]
						w.delivered(maxPayload, now.Sub(p.mark.sent), now, true, p.mark)
						if tick >= 15000 {
							bytes += maxPayload
						}
					}
					if tick%200 == 0 {
						// A shared queue delays the independent control carrier as well.
						control := 160*ms + max(0, next.Sub(now))
						if tick%1800 == 200 {
							control = max(control, 815*ms)
						}
						echoes = append(echoes, echo{now, now.Add(control)})
						m.samples = append(m.samples, control)
					}
					// Separate writers can complete out of order. The sender
					// cannot observe queueing until the receipt actually returns.
					pending := echoes[:0]
					for _, e := range echoes {
						if now.Before(e.due) {
							pending = append(pending, e)
							continue
						}
						w.observeInteractive(now.Sub(e.start), now)
						if !early {
							w.recovery = receiptRecovery{}
						}
					}
					echoes = pending
					for {
						if w.flight+maxPayload > w.publicationAllowanceAt(now) {
							w.limited = true
							break
						}
						if !w.pacer.ready(maxPayload, w.pacingRate(now), now) {
							break
						}
						mark := w.sent(maxPayload, now, true)
						w.pacer.admitted(maxPayload)
						next = maxTime(next, now).Add(time.Second * maxPayload * 8 / time.Duration(capacity*1_000_000))
						q = append(q, packet{mark, next.Add(470 * ms)})
						m.peak = max(m.peak, w.flight)
					}
				}
				m.releases = w.receiptRecoveryProbes
				m.mbps = float64(bytes) * 8 / 5e6
				v := m.samples
				slices.Sort(v)
				t.Logf("%s change_ms=%d trial=%t goodput_last_5s=%.3f probes=%d peak=%d CONTROL n=100 min/median/p95/max=%s/%s/%s/%s", tc.name, cut, early, m.mbps, m.releases, m.peak, v[0], (v[49]+v[50])/2, v[94], v[99])
				return m
			}
			prev, cur := run(false), run(true)
			if prev.releases != 0 || cur.mbps <= 0 || cur.peak > maxPendingBytes {
				t.Fatal(tc.name, "progress or credit")
			}
			if tc.second > 5 && (cur.releases == 0 || cur.mbps <= prev.mbps) {
				t.Fatal(tc.name, "stuck on fixed hold")
			}
			if tc.first == 5 && tc.second == 5 && (cur.releases != 0 || cur.mbps != prev.mbps || cur.peak != prev.peak) {
				t.Fatal(tc.name, "false recovery")
			}
			if (cur.samples[49]+cur.samples[50])/2 > 400*time.Millisecond || cur.samples[94] > time.Second || cur.samples[99] > 1500*time.Millisecond {
				t.Fatal(tc.name, "unbounded discovery after control stall")
			}
		}
	}
}
