package outlook

// Absolute limits and committed offsets refer to one authenticated epoch.
// The session owner updates all four counters in one decision.
type Credit struct {
	StreamLimit, StreamSent   uint64
	SessionLimit, SessionSent uint64
	FlightLimit, InFlight     uint64
	LocalBufferFree           uint64
}

func remaining(limit, used uint64) uint64 {
	if used >= limit {
		return 0
	}
	return limit - used
}

func (c Credit) SendableNewBytes() uint64 {
	return min(remaining(c.StreamLimit, c.StreamSent),
		remaining(c.SessionLimit, c.SessionSent),
		remaining(c.FlightLimit, c.InFlight), c.LocalBufferFree)
}
