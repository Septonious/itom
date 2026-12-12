package conductor_test

import (
	"testing"
	"time"

	"itom.local/engine/conductor"
	q "itom.local/engine/qualification"
)

// TestHomeBoundaryStudy is an external overlay on the standalone model.
// Report every variant before returning a failing verdict for any gate miss.
func TestHomeBoundaryStudy(t *testing.T) {
	cfg := conductor.Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: homeTarget}
	for _, tc := range []struct{ us, shift, store int }{
		{1000, 0, 40}, {500, 0, 40}, {250, 0, 40}, {100, 0, 40},
		{1000, 35, 40}, {1000, 125, 40}, {1000, 225, 40}, {250, 125, 40},
		{1000, 0, 41}, {1000, 0, 45}, {250, 0, 45},
	} {
		c, err := q.HomeCampaign("plus", 1, 60*time.Second, time.Duration(tc.store)*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if tc.shift > 0 {
			offset := time.Duration(tc.shift) * time.Millisecond
			c.Scenario.Step = 5 * time.Millisecond
			c.Scenario.Duration += offset
			c.Workloads[len(c.Workloads)-1].Until += offset
			for i := 1; i < len(c.Workloads); i++ {
				c.Workloads[i-1].Until += offset
				c.Workloads[i].At += offset
			}
			for i := range c.Scenario.Probes {
				p := &c.Scenario.Probes[i]
				if p.At >= 5*time.Second {
					p.At += offset
					p.Deadline += offset
				}
			}
		}
		sha, err := c.SHA256()
		if err != nil {
			t.Fatal(err)
		}
		b := simulate(t, c, cfg, time.Duration(tc.us)*time.Microsecond, responsive)
		var times []time.Duration
		var attempts, near, exact, late int
		var worst, service, wait time.Duration
		var phase, dir, index int
		for i, s := range b.stats {
			for d, v := range s {
				attempts += v.attempts
				if len(v.queued) != v.attempts || len(v.data) != len(v.queued) || v.received != v.offered {
					t.Fatal("loss", i, d)
				}
				for j, r := range v.queued {
					if r >= 195*time.Millisecond {
						near++
					}
					if r == homeTarget {
						exact++
					}
					if r > homeTarget {
						late++
					}
					if r > worst {
						worst, service, wait, phase, dir, index = r, v.data[j], r-v.data[j], i, d, j
					}
				}
				times = append(times, v.queued...)
			}
		}
		dist, err := q.RTT(times)
		if err != nil || dist.Max != worst {
			t.Fatal(err, dist)
		}
		t.Logf("grid_us=%d shift_ms=%d store_ms=%d attempts=%d loss=0 near=%d exact=%d late=%d rtt=%+v worst_phase=%d dir=%d receiptIndex=%d wait=%v grantToReceipt=%v fixture=%s", tc.us, tc.shift, tc.store, attempts, near, exact, late, dist, phase, dir, index, wait, service, sha)
		if late != 0 {
			t.Errorf("grid=%d us shift=%d ms store=%d ms: %d receipts above %v", tc.us, tc.shift, tc.store, late, homeTarget)
		}
	}
}
