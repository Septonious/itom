package mailstream

import (
	"testing"
	"time"
)

func TestRC3DesktopFlightOwnsOrdinaryCongestion(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		owner, enabled, cellular bool
		tail                     time.Duration
		action                   string
		workers                  int
	}{
		{"desktop_flight", true, true, false, 550 * time.Millisecond, "flight_guard_backoff", 8},
		{"desktop_severe", true, true, false, 850 * time.Millisecond, "backoff", 7},
		{"legacy", false, true, false, 550 * time.Millisecond, "backoff", 7},
		{"cellular", false, true, true, 550 * time.Millisecond, "backoff", 7},
		{"disabled", true, false, false, 550 * time.Millisecond, "backoff", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			d := directionCapacity{limit: 8, maximum: 8, corroboratedBackoff: true, localQueueLimited: true, flightOwnsBackoff: tc.enabled, homeQueueOwner: tc.owner, cellular: tc.cellular}
			d.update(now, 0, false)
			for range 6 {
				d.observeDelay(tc.tail)
			}
			w, _ := d.update(now.Add(time.Second), 18_000_000, true)
			if w.WorkerAfter != tc.workers || w.WorkerAction != tc.action || w.GrantDemandRemainingUS != 0 {
				t.Fatal(w)
			}
		})
	}
	now := time.Now()
	d := directionCapacity{limit: 8, maximum: 8, corroboratedBackoff: true, flightOwnsBackoff: true, homeQueueOwner: true, localQueueLimited: true}
	d.update(now, 0, false)
	d.update(now.Add(time.Second), 0, true)
	w, _ := d.update(now.Add(2*time.Second), 0, true)
	if w.WorkerAfter != 7 || w.WorkerAction != "backoff" {
		t.Fatal("hard stall ignored", w)
	}
}
