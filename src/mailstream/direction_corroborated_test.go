package mailstream

import (
	"testing"
	"time"
)

func TestRC3CorroboratedDesktopWorkerBackoff(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		active, cellular, limited bool
		tail                      time.Duration
		want                      string
		workers                   int
	}{
		{"provider_tail", true, false, false, 380 * time.Millisecond, "uncorroborated_delay", 8},
		{"local_queue", true, false, true, 380 * time.Millisecond, "backoff", 7},
		{"cellular", true, true, false, 380 * time.Millisecond, "backoff", 7},
		{"disabled", false, false, false, 380 * time.Millisecond, "backoff", 7},
		{"severe", true, false, false, 800 * time.Millisecond, "backoff", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			d := directionCapacity{limit: 8, maximum: 8, cellular: tc.cellular, corroboratedBackoff: tc.active, localQueueLimited: tc.limited}
			d.update(now, 0, false)
			for range 6 {
				d.observeDelay(tc.tail)
			}
			w, _ := d.update(now.Add(time.Second), 18_000_000, true)
			if w.WorkerAfter != tc.workers || w.WorkerAction != tc.want || w.GrantDemandRemainingUS != 0 {
				t.Fatal(w)
			}
		})
	}
	now := time.Now()
	d := directionCapacity{limit: 8, maximum: 8, corroboratedBackoff: true}
	d.update(now, 0, false)
	d.update(now.Add(time.Second), 0, true)
	w, _ := d.update(now.Add(2*time.Second), 0, true)
	if w.WorkerAfter != 7 || w.WorkerAction != "backoff" {
		t.Fatal("hard stall not backed off", w)
	}
}

func TestRC3CorroboratedRestoreTrial(t *testing.T) {
	for _, tc := range []struct {
		name    string
		rate    uint64
		tail    time.Duration
		queue   bool
		want    string
		workers int
	}{
		{"accepted", 20_000_000, 295 * time.Millisecond, false, "restore_accepted", 6},
		{"rate_loss", 17_000_000, 295 * time.Millisecond, false, "restore_rejected", 5},
		{"tail_growth", 20_000_000, 330 * time.Millisecond, false, "restore_rejected", 5},
		{"local_queue", 20_000_000, 295 * time.Millisecond, true, "restore_rejected", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			d := directionCapacity{limit: 5, maximum: 8, corroboratedBackoff: true}
			d.update(now, 0, false)
			for range 6 {
				d.observeDelay(300 * time.Millisecond)
			}
			w, _ := d.update(now.Add(time.Second), 18_000_000, true)
			if w.WorkerAfter != 6 || w.WorkerAction != "restore_started" || w.GrantDemandRemainingUS != 0 {
				t.Fatal(w)
			}
			d.localQueueLimited = tc.queue
			for range 6 {
				d.observeDelay(tc.tail)
			}
			w, _ = d.update(now.Add(2*time.Second), 18_000_000+tc.rate, true)
			if w.WorkerAfter != tc.workers || w.WorkerAction != tc.want || w.GrantDemandRemainingUS != 0 {
				t.Fatal(w)
			}
		})
	}
}
