package mailbox

import (
	"context"
	"itom.local/mailstream/pathdiag"
	"sync"
	"time"
)

// ProbePath records the authenticated NOOP on this exact connection. TLS
// wire timestamps are the last successful underlying read/write, not packet
// captures or proof of which packet acknowledged the command.
type PathProbe struct {
	Wire            []WireEvent         `json:"wire,omitempty"`
	WireDropped     int                 `json:"wire_dropped"`
	Connection      pathdiag.Connection `json:"connection"`
	StartedNS       int64               `json:"started_unix_ns"`
	DurationUS      int64               `json:"noop_us"`
	Before          *pathdiag.TCP       `json:"tcp_before,omitempty"`
	After           *pathdiag.TCP       `json:"tcp_after,omitempty"`
	LastWireWriteNS int64               `json:"last_wire_write_unix_ns,omitempty"`
	LastWireReadNS  int64               `json:"last_wire_read_unix_ns,omitempty"`
	OK              bool                `json:"ok"`
	Reason          string              `json:"reason,omitempty"`
}

func (c *Client) ProbePath(ctx context.Context) (PathProbe, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := PathProbe{Connection: c.path, Before: pathdiag.ReadTCP(c.conn.Conn), StartedNS: time.Now().UnixNano()}
	capture := &wireCapture{started: p.StartedNS}
	c.conn.pathCapture.Store(capture)
	d, err := c.pingLocked(ctx)
	finished := time.Now().UnixNano()
	c.conn.pathCapture.Store(nil)
	p.Wire, p.WireDropped = capture.snapshot(finished)
	p.DurationUS = d.Microseconds()
	p.OK = err == nil
	p.Reason = FailureReason(err)
	p.After = pathdiag.ReadTCP(c.conn.Conn)
	p.LastWireWriteNS = c.conn.lastWrite.Load()
	p.LastWireReadNS = c.conn.lastRead.Load()
	// Do not attribute previous LOGIN/NOOP traffic to this sample.
	if p.LastWireWriteNS < p.StartedNS || p.LastWireWriteNS > finished {
		p.LastWireWriteNS = 0
	}
	if p.LastWireReadNS < p.StartedNS || p.LastWireReadNS > finished {
		p.LastWireReadNS = 0
	}
	return p, err
}

// WireEvent contains only timing, direction and byte count below TLS. Reads
// begun before the probe have no begin timestamp. No data bytes are retained.
type WireEvent struct {
	Direction string `json:"direction"`
	BeginNS   int64  `json:"begin_unix_ns,omitempty"`
	EndNS     int64  `json:"end_unix_ns"`
	Bytes     int    `json:"bytes"`
}
type wireCapture struct {
	mu             sync.Mutex
	started        int64
	events         [32]WireEvent
	count, dropped int
}

func (c *cappedConn) recordWire(original *wireCapture, began time.Time, ended int64, dir string, n int) {
	active := c.pathCapture.Load()
	if active == nil {
		return
	}
	event := WireEvent{Direction: dir, EndNS: ended, Bytes: n}
	if original == active && !began.IsZero() {
		event.BeginNS = began.UnixNano()
	}
	active.mu.Lock()
	defer active.mu.Unlock()
	if event.EndNS < active.started {
		return
	}
	if active.count == len(active.events) {
		active.dropped++
		return
	}
	active.events[active.count] = event
	active.count++
}
func (c *wireCapture) snapshot(finished int64) ([]WireEvent, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]WireEvent, 0, c.count)
	for _, e := range c.events[:c.count] {
		if e.EndNS <= finished {
			out = append(out, e)
		}
	}
	return out, c.dropped
}
