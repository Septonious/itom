package mailstream

import "time"

// RTT only selects the constrained-link controller. Its independent receipt
// clocks still estimate the available rate in each direction.
type bearerDelayGuard struct {
	active     bool
	high       int
	severe     int
	healthy    int
	lastSample time.Time
}

// Require three high session probes, or two consecutive severe ones.
// Leave the guard after sustained healthy, quiet observations. A good RTT
// during an active transfer can be the result of the guard doing its job.
func (g *bearerDelayGuard) observe(rtt time.Duration, now time.Time, busy bool) bool {
	if now.Sub(g.lastSample) > 5*time.Second {
		g.high, g.severe, g.healthy = 0, 0, 0
	}
	g.lastSample = now
	if !g.active {
		if rtt < 350*time.Millisecond {
			g.high, g.severe = 0, 0
			return false
		}
		g.high++
		if rtt >= 700*time.Millisecond {
			g.severe++
		} else {
			g.severe = 0
		}
		if g.high == 3 || g.severe == 2 {
			g.active = true
			return true
		}
		return false
	}
	if busy || rtt >= 200*time.Millisecond {
		g.healthy = 0
		return false
	}
	g.healthy++
	if g.healthy < 10 {
		return false
	}
	g.active, g.high, g.severe, g.healthy = false, 0, 0, 0
	return true
}
