package main

import (
	"sync"
	"time"

	"itom.local/qualification/internal/propagation"
)

// A pipelined propagation queue, not a sleep on each application Write. All
// sockets and both directions share this endpoint's finite serialization rate.
// This models application-visible RTT/bandwidth, not radio loss or kernel cwnd.
type network struct {
	cell                                  *cellularCycle
	mu                                    sync.Mutex
	next                                  time.Time
	start                                 time.Time
	readBitsPerSecond, writeBitsPerSecond int64
	readNext, writeNext                   time.Time
	bitsPerSecond                         int64
	dipStart                              time.Time
	dipDuration                           time.Duration
	dipBitsPerSecond                      int64
	rtts                                  []time.Duration
	step                                  time.Duration
	link                                  propagation.Link
}

func (n *network) schedule(size int, outgoing bool) time.Time {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	if n.cell != nil {
		return n.scheduleCellular(size, outgoing, now)
	}
	rate, next := n.bitsPerSecond, &n.next
	if n.readBitsPerSecond > 0 && n.writeBitsPerSecond > 0 {
		rate, next = n.readBitsPerSecond, &n.readNext
		if outgoing {
			rate, next = n.writeBitsPerSecond, &n.writeNext
		}
	}
	begin := maxTime(now, *next)
	*next = n.serializationEnd(begin, int64(size)*8, rate)
	rtt := n.rtts[int(time.Since(n.start)/n.step)%len(n.rtts)]
	return next.Add(rtt / 2)
}

// Integrate finite link service across the dip boundaries, including bytes
// queued before the rate changes. The same queue is shared by every socket.
func (n *network) serializationEnd(begin time.Time, bits, baseRate int64) time.Time {
	for {
		rate := baseRate
		var boundary time.Time
		if n.dipBitsPerSecond > 0 {
			start := n.dipStart
			end := start.Add(n.dipDuration)
			if begin.Before(start) {
				boundary = start
			} else if begin.Before(end) {
				rate, boundary = n.dipBitsPerSecond, end
			}
		}
		needed := time.Duration((bits*int64(time.Second) + rate - 1) / rate)
		if boundary.IsZero() || !begin.Add(needed).After(boundary) {
			return begin.Add(needed)
		}
		bits -= int64(boundary.Sub(begin)) * rate / int64(time.Second)
		begin = boundary
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
