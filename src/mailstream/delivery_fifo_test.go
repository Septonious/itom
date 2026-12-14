package mailstream

import (
	"container/heap"
	"slices"
	"testing"
	"time"
)

// These are controller regressions, separate from the native IMAP replays.
// Vary the launch offset to expose aliasing with paced bursts and batched
// receipts. Capacity is a wire rate. Each source sends for 15 seconds.
type receiptLink struct {
	name          string
	mbps          int
	data, control time.Duration
}

func TestDeliveryWithDelayedControl(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []receiptLink{
		{"handset", 40, 215 * ms, 160 * ms},
		{"slow_reader", 40, 410 * ms, 160 * ms},
		{"home", 250, 120 * ms, 70 * ms},
		{"long_reader", 7, 650 * ms, 200 * ms},
		{"border", 16, 425 * ms, 125 * ms},
		{"radio", 20, 260 * ms, 180 * ms},
		{"slow", 5, 210 * ms, 145 * ms},
		{"rapid", 100, 180 * ms, 90 * ms},
		{"loaded", 40, 270 * ms, 190 * ms},
		{"limited", 7, 325 * ms, 170 * ms},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, offset := range []int{0, 30, 65} {
				samples, rate, activations := tc.run(t, offset, nil)
				slices.Sort(samples)
				median := (samples[74] + samples[75]) / 2
				t.Logf("offset=%d tail_Mbps=%.2f activations=%d control n=150 min/median/p95/max=%v/%v/%v/%v", offset, rate, activations, samples[0], median, samples[142], samples[149])
				// The 650 ms reader was already flow-limited at 2.73 Mbps
				// in the baseline. Guard that rate separately from wire capacity.
				floor := .75 * float64(tc.mbps)
				if tc.name == "long_reader" {
					floor = 2.5
				}
				if rate < floor {
					t.Errorf("offset %d: tail delivery %.2f Mbps", offset, rate)
				}
				if median > 400*ms {
					t.Errorf("offset %d: median %v above 400 ms", offset, median)
				}
			}
		})
	}
}

// Alternate the starting phase of the generated mobile provider's access
// latency and the launch phase of control traffic independently. A changing
// propagation delay alone must not strand delivery on a fast bearer.
func TestFastDeliveryWithVariableLatency(t *testing.T) {
	const ms = time.Millisecond
	radio := []time.Duration{30 * ms, 45 * ms, 85 * ms, 150 * ms, 70 * ms, 120 * ms, 50 * ms, 95 * ms}
	for _, capacity := range []int{40, 88, 170} {
		tc := receiptLink{name: "variable", mbps: capacity, data: 110 * ms, control: 40 * ms}
		for phase := range radio {
			delays := slices.Concat(radio[phase:], radio[:phase])
			for _, offset := range []int{0, 30, 65} {
				samples, rate, _ := tc.run(t, offset, delays)
				slices.Sort(samples)
				median := (samples[74] + samples[75]) / 2
				t.Logf("Mbps=%d phase=%d offset=%d tail_Mbps=%.3f control n=150 min/median/p95/max=%v/%v/%v/%v", capacity, phase, offset, rate, samples[0], median, samples[142], samples[149])
				if rate < .75*float64(capacity) || median > 400*ms {
					t.Errorf("capacity=%d phase=%d offset=%d delivery=%.3f Mbps median=%v", capacity, phase, offset, rate, median)
				}
			}
		}
	}
}

// Serialize encoded bytes before scheduling a DATA callback. Control
// waits behind the same FIFO but does not signal pressure until its reply.
func (tc receiptLink) run(t *testing.T, offset int, delays []time.Duration) ([]time.Duration, float64, uint64) {
	t.Helper()
	const ms = time.Millisecond
	start := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true}
	var pending radioReceipts
	var probes []radioReceipt
	var observations []time.Duration
	var delivered, sent, tail int
	end := start
	const n = 32 << 10
	const duration = 15000
	// Full nonzero ASCII85 words expand four bytes to five before line wrapping.
	const wire = n*5/4 + 2*((n*5/4+ascii85LineWidth-1)/ascii85LineWidth)
	for tick := 0; tick < duration+5000; tick++ {
		now := start.Add(time.Duration(tick) * ms)
		var extra time.Duration
		if len(delays) > 0 {
			extra = delays[(tick/500)%len(delays)]
		}
		for len(pending) > 0 && !pending[0].at.After(now) {
			r := heap.Pop(&pending).(radioReceipt)
			w.delivered(n, now.Sub(r.sent), now, true, r.mark)
			delivered += n
			if tick >= duration-5000 && tick < duration {
				tail += n
			}
		}
		if tick < duration && tick%100 == offset {
			// Occasionally an unrelated provider delay reorders control replies.
			delay := tc.control + extra + max(0, end.Sub(now))
			if (tick/100)%37 == 15 {
				delay += 360 * ms
			}
			probes = append(probes, radioReceipt{sent: now, at: now.Add(delay)})
		}
		outstanding := probes[:0]
		for _, r := range probes {
			if now.Before(r.at) {
				outstanding = append(outstanding, r)
				continue
			}
			observations = append(observations, now.Sub(r.sent))
			w.observeInteractive(now.Sub(r.sent), now)
		}
		probes = outstanding
		if tick >= duration || tick%5 != 0 {
			continue
		}
		for i := 0; i < 32; i++ {
			if w.flight+n > w.publicationAllowanceAt(now) {
				w.limited = true
				break
			}
			if !w.pacer.ready(n, w.pacingRate(now), now) {
				break
			}
			mark := w.sent(n, now, true)
			w.pacer.admitted(n)
			sent += n
			end = maxTime(end, now).Add(time.Second * wire * 8 / time.Duration(tc.mbps*1_000_000))
			// Vary the full-body return independently. Round up to a callback
			// batch boundary so a single arrival can release several records.
			target := end.Add(tc.data + extra + time.Duration(sent/n%4)*15*ms)
			const batch = 50 * ms
			due := start.Add((target.Sub(start) + batch - 1) / batch * batch)
			heap.Push(&pending, radioReceipt{sent: now, at: due, mark: mark})
		}
	}
	if delivered != sent || w.flight != 0 || w.bulkFlight != 0 || len(observations) != 150 {
		t.Fatal("incomplete accounting")
	}

	return observations, float64(tail) * 8 / 5e6, w.relativeGuardActivations
}
