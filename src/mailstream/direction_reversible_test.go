package mailstream

import (
	"testing"
	"time"
)

func TestRC3ProductiveDesktopReductionTrial(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rate1, rate2 uint64
		tail1, tail2 time.Duration
		want         string
		workers      int
	}{
		{"ineffective", 15_300_000, 16_887_500, 358 * time.Millisecond, 333 * time.Millisecond, "backoff_trial_rejected", 6},
		{"effective", 19_000_000, 18_000_000, 310 * time.Millisecond, 295 * time.Millisecond, "backoff_trial_accepted", 5},
		{"higher_tail", 19_000_000, 19_000_000, 380 * time.Millisecond, 390 * time.Millisecond, "backoff_trial_rejected", 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			d := directionCapacity{limit: 6, maximum: 8, reversibleBackoff: true}
			d.update(now, 0, false)
			var consumed uint64
			step := func(rate uint64, tail time.Duration, slow bool) CompactDirectionWindow {
				now = now.Add(time.Second)
				consumed += rate
				for i := 0; i < 6; i++ {
					delay := 100 * time.Millisecond
					if slow || i == 0 {
						delay = tail
					}
					d.observeDelay(delay)
				}
				w, ok := d.update(now, consumed, true)
				if !ok {
					t.Fatal("window missing")
				}
				return w
			}
			w := step(18_412_500, 351*time.Millisecond, true)
			if w.WorkerAction != "backoff_trial_started" || w.WorkerAfter != 5 || w.GrantDemandRemainingUS != 0 {
				t.Fatal(w)
			}
			w = step(tc.rate1, tc.tail1, false)
			if w.WorkerAction != "backoff_trial_observed" {
				t.Fatal(w)
			}
			w = step(tc.rate2, tc.tail2, false)
			if w.WorkerAction != tc.want || w.WorkerAfter != tc.workers || w.GrantDemandRemainingUS != 0 {
				t.Fatal(w)
			}
			w = step(18_000_000, 400*time.Millisecond, true)
			if w.WorkerAfter != tc.workers {
				t.Fatal("hold did not prevent oscillation", w)
			}
		})
	}
}

func TestRC3DesktopReductionRetainsWeakLinkSafety(t *testing.T) {
	for _, tc := range []struct {
		name              string
		cellular, enabled bool
		rate              uint64
		tail              time.Duration
	}{
		{"cellular", true, true, 18_000_000, 400 * time.Millisecond},
		{"disabled", false, false, 18_000_000, 400 * time.Millisecond},
		{"weak", false, true, 5_000_000, 400 * time.Millisecond},
		{"severe", false, true, 18_000_000, 800 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			d := directionCapacity{limit: 8, maximum: 8, cellular: tc.cellular, reversibleBackoff: tc.enabled}
			d.update(now, 0, false)
			for i := 0; i < 6; i++ {
				d.observeDelay(tc.tail)
			}
			w, ok := d.update(now.Add(time.Second), tc.rate, true)
			if !ok || w.WorkerAction != "backoff" || w.WorkerAfter != 7 || d.reductionTrial {
				t.Fatal(w)
			}
		})
	}
}
