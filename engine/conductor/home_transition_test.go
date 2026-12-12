package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	q "itom.local/engine/qualification"
)

// Keep the original burst/idle campaign intact. During these additional
// cycles, light demand changes without waiting for outstanding work to drain.
// "Streams" are logical offers in this simulator, not live TCP connections.
func TestHomeTransitions(t *testing.T) {
	if testing.Short() {
		t.Skip("extended overlapping workload and publication delay sweep")
	}
	cfg := conductor.Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: homeTarget}
	delays := [...]time.Duration{40, 45, 41, 44, 42, 45, 43}
	for _, seconds := range []int{15, 60} {
		for offset := range delays {
			for _, grid := range []time.Duration{time.Millisecond, 500 * time.Microsecond, 250 * time.Microsecond} {
				t.Run(fmt.Sprintf("%ds/offset%d/%s", seconds, offset, grid), func(t *testing.T) {
					c := transitionCampaign(t, seconds, offset, delays[:])
					sha, err := c.SHA256()
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("campaign=%s", sha)
					b := simulate(t, c, cfg, grid, responsive)
					b.check(t)
				})
			}
		}
	}
}

func transitionCampaign(t *testing.T, seconds, offset int, delays []time.Duration) q.Campaign {
	t.Helper()
	c, err := q.HomeCampaign("plus", 1, time.Duration(seconds)*time.Second, 40*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	c.Scenario.Name += "-transitions"
	// The seven-second publication cycle moves relative to the four-second RTT cycle.
	for i := range c.Scenario.Phases {
		c.Scenario.Phases[i].StoreDelay = delays[(i+offset)%len(delays)] * time.Millisecond
	}
	rates := [...]q.Offer{
		{Streams: 1, OfferedBPS: 100_000},
		{Streams: 4, OfferedBPS: 2_000_000},
		{Streams: 8, OfferedBPS: 5_000_000},
		{Streams: 1, OfferedBPS: 500_000},
		{Streams: 8, OfferedBPS: 2_000_000},
		{Streams: 4, OfferedBPS: 500_000},
		{Streams: 1, OfferedBPS: 100_000},
	}
	// Preserve the initial idle, the drain after each cycle and all bulk phases.
	for _, start := range []int{1, len(rates) + 2} {
		for i, up := range rates {
			w := &c.Workloads[start+i]
			if w.Until-w.At != 3*time.Second || (w.Kind != "idle" && w.Kind != "light") {
				t.Fatal("unexpected offer schedule")
			}
			w.Kind, w.UnitBytes = "light", 1024
			w.Up, w.Down = up, rates[len(rates)-1-i]
		}
	}
	return c
}
