package main

import "time"

// The variable-cellular benchmark in the 2.0 plan specifies these rates and
// raw RTTs. Three seconds per state is a synthetic sensitivity parameter.
// Outgoing is provider->phone (downlink). No TCP stream bytes are discarded.
const cellStep = 3 * time.Second

type cellularState struct {
	UpMbps   int64 `json:"up_mbps"`
	DownMbps int64 `json:"down_mbps"`
	RTTMs    int64 `json:"raw_rtt_ms"`
}

var cellularStates = [...]cellularState{
	{UpMbps: 10, DownMbps: 20, RTTMs: 30},
	{UpMbps: 1, DownMbps: 1, RTTMs: 200},
	{UpMbps: 10, DownMbps: 20, RTTMs: 50},
}

// The network mutex protects the origin and both shared direction queues.
type cellularCycle struct {
	origin time.Time
}

func (n *network) startCellularCycle(stage string, now time.Time) {
	if n.cell == nil || !n.cell.origin.IsZero() {
		return
	}
	switch stage {
	case "download", "upload", "duplex":
		// Commitments made during session setup keep their original service.
		n.cell.origin = maxTime(now, maxTime(n.readNext, n.writeNext))
	}
}

func (c *cellularCycle) state(at time.Time) (cellularState, time.Time) {
	if c.origin.IsZero() || at.Before(c.origin) {
		return cellularStates[0], c.origin
	}
	elapsed := at.Sub(c.origin)
	index := (elapsed / cellStep) % time.Duration(len(cellularStates))
	return cellularStates[index], at.Add(cellStep - elapsed%cellStep)
}

// Link presents chunks of at most 16 KiB, so size * 8 * 1e9 fits in int64.
// Keep bit-nanoseconds through boundaries: rounding separately at each step
// would create or destroy a fractional bit that is still in service.
func (c *cellularCycle) finish(at time.Time, size int, outgoing bool) time.Time {
	work := int64(size) * 8 * int64(time.Second)
	for work > 0 {
		state, boundary := c.state(at)
		rate := state.UpMbps * 1_000_000
		if outgoing {
			rate = state.DownMbps * 1_000_000
		}
		needed := time.Duration((work + rate - 1) / rate)
		if boundary.IsZero() || needed <= boundary.Sub(at) {
			return at.Add(needed)
		}
		work -= int64(boundary.Sub(at)) * rate
		at = boundary
	}
	return at
}

func (n *network) scheduleCellular(size int, outgoing bool, now time.Time) time.Time {
	next := &n.readNext
	if outgoing {
		next = &n.writeNext
	}
	*next = n.cell.finish(maxTime(now, *next), size, outgoing)
	// Apply the propagation of the phase in which this chunk leaves the link.
	state, _ := n.cell.state(*next)
	return next.Add(time.Duration(state.RTTMs) * time.Millisecond / 2)
}
