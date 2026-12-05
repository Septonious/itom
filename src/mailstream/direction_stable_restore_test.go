package mailstream

import (
	"testing"
	"time"
)

func TestRC3StableRestoreUsesConsecutiveWindows(t *testing.T) {
	for _, tc := range []struct {
		name       string
		trialRates [3]uint64
		trialTails [3]time.Duration
		queue      bool
		want       string
		workers    int
	}{
		{"productive", [3]uint64{18_000_000, 20_000_000, 19_000_000}, [3]time.Duration{320 * time.Millisecond, 330 * time.Millisecond, 320 * time.Millisecond}, false, "restore_accepted", 6},
		{"low_rate", [3]uint64{18_000_000, 17_000_000, 18_000_000}, [3]time.Duration{320 * time.Millisecond, 330 * time.Millisecond, 320 * time.Millisecond}, false, "restore_rejected", 5},
		{"higher_tail", [3]uint64{20_000_000, 20_000_000, 20_000_000}, [3]time.Duration{320 * time.Millisecond, 400 * time.Millisecond, 320 * time.Millisecond}, false, "restore_rejected", 5},
		{"local_pressure", [3]uint64{20_000_000, 20_000_000, 20_000_000}, [3]time.Duration{320 * time.Millisecond, 330 * time.Millisecond, 320 * time.Millisecond}, true, "restore_rejected", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			d := directionCapacity{limit: 5, maximum: 8, corroboratedBackoff: true, stableRestore: true}
			d.update(now, 0, false)
			var total uint64
			step := func(rate uint64, tail time.Duration, queue bool) CompactDirectionWindow {
				now = now.Add(time.Second)
				total += rate
				d.localQueueLimited = queue
				for range 5 {
					d.observeDelay(140 * time.Millisecond)
				}
				d.observeDelay(tail)
				w, _ := d.update(now, total, true)
				if w.GrantDemandRemainingUS != 0 {
					t.Fatal("grant gate relaxed", w)
				}
				return w
			}
			for i, rate := range []uint64{18_000_000, 16_000_000, 19_000_000} {
				w := step(rate, 330*time.Millisecond, false)
				if i < 2 && w.WorkerAfter != 5 {
					t.Fatal("insufficient reference", w)
				}
				if i == 2 && (w.WorkerAfter != 6 || w.WorkerAction != "restore_started") {
					t.Fatal(w)
				}
			}
			var w CompactDirectionWindow
			for i, rate := range tc.trialRates {
				w = step(rate, tc.trialTails[i], tc.queue)
				if tc.queue {
					break
				}
				if i < 2 && w.WorkerAction != "restore_observed" {
					t.Fatal("early decision", w)
				}
			}
			if w.WorkerAfter != tc.workers || w.WorkerAction != tc.want || d.restoreTrial || d.restoreReference.count != 0 {
				t.Fatal(w)
			}
		})
	}
}
