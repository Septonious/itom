// Package propagation models full-duplex propagation in local test fixtures.
package propagation

import (
	"context"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Link shares one service schedule and byte accounting across the sockets
// accepted by a listener. Schedule must be safe for concurrent calls.
type Link struct {
	Schedule  func(size int, outgoing bool) time.Time
	Bytes     atomic.Uint64
	PeakBytes atomic.Int64
	queued    atomic.Int64
}

func (n *Link) enqueued(size int) {
	queued := n.queued.Add(int64(size))
	for old := n.PeakBytes.Load(); queued > old && !n.PeakBytes.CompareAndSwap(old, queued); old = n.PeakBytes.Load() {
	}
}

type packet struct {
	body  []byte
	ready time.Time
	err   error
}
type delayedConn struct {
	net.Conn
	network          *Link
	ctx              context.Context
	cancel           context.CancelFunc
	in, out          chan packet
	readMu, writeMu  sync.Mutex
	mu               sync.Mutex
	rd, wd           time.Time
	changed, closing chan struct{}
	current          packet
	once             sync.Once
	pending          atomic.Int64
}

func shape(parent context.Context, conn net.Conn, network *Link) *delayedConn {
	ctx, cancel := context.WithCancel(parent)
	c := &delayedConn{Conn: conn, network: network, ctx: ctx, cancel: cancel, in: make(chan packet, 32), out: make(chan packet, 32), changed: make(chan struct{}), closing: make(chan struct{})}
	go c.readPump()
	go c.writePump()
	return c
}
func (c *delayedConn) readPump() {
	defer close(c.in)
	for {
		body := make([]byte, 16<<10)
		n, err := c.Conn.Read(body)
		p := packet{err: err}
		if n > 0 {
			p.body = body[:n]
			p.ready = c.network.Schedule(n, false)
			c.network.enqueued(n)
			c.network.Bytes.Add(uint64(n))
		}
		select {
		case c.in <- p:
		case <-c.ctx.Done():
			if n > 0 {
				c.network.queued.Add(-int64(n))
			}
			return
		}
		if err != nil {
			return
		}
	}
}
func (c *delayedConn) writePump() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case p := <-c.out:
			// The caller already owns a successful Write result. In
			// particular, TLS can now expire its write deadline on close.
			if delay := time.Until(p.ready); delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-timer.C:
				case <-c.ctx.Done():
					timer.Stop()
					return
				}
			}
			_, err := writeFull(c.Conn, p.body)
			c.network.queued.Add(-int64(len(p.body)))
			c.pending.Add(-int64(len(p.body)))
			if err != nil {
				c.cancel()
				c.Conn.Close()
				return
			}
			c.network.Bytes.Add(uint64(len(p.body)))
		}
	}
}
func writeFull(w io.Writer, body []byte) (int, error) {
	total := 0
	for len(body) > 0 {
		n, err := w.Write(body)
		total += n
		body = body[n:]
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.ErrNoProgress
		}
	}
	return total, nil
}
func (c *delayedConn) waitRead(ready time.Time) error {
	for {
		c.mu.Lock()
		deadline := c.rd
		changed := c.changed
		c.mu.Unlock()
		now := time.Now()
		if !deadline.IsZero() && !deadline.After(now) {
			return os.ErrDeadlineExceeded
		}
		if !ready.After(now) {
			return nil
		}
		end := ready
		if !deadline.IsZero() && deadline.Before(end) {
			end = deadline
		}
		timer := time.NewTimer(time.Until(end))
		select {
		case <-c.ctx.Done():
			timer.Stop()
			return net.ErrClosed
		case <-changed:
			timer.Stop()
		case <-timer.C:
		}
	}
}
func (c *delayedConn) Read(dst []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	for len(c.current.body) == 0 && c.current.err == nil {
		select {
		case p, ok := <-c.in:
			if !ok {
				return 0, io.EOF
			}
			c.current = p
		case <-c.ctx.Done():
			return 0, net.ErrClosed
		}
	}
	if err := c.waitRead(c.current.ready); err != nil {
		return 0, err
	}
	n := copy(dst, c.current.body)
	c.current.body = c.current.body[n:]
	c.network.queued.Add(-int64(n))
	err := c.current.err
	if len(c.current.body) > 0 {
		err = nil
	}
	if n > 0 {
		return n, nil
	}
	c.current = packet{}
	return 0, err
}

// Single producer under writeMu. A full queue is backpressure on this
// Write. The underlying TCP writer drains bytes already accepted.
func (c *delayedConn) enqueue(p packet) error {
	for {
		c.mu.Lock()
		deadline, changed := c.wd, c.changed
		c.mu.Unlock()
		var timeout <-chan time.Time
		var timer *time.Timer
		if !deadline.IsZero() {
			if !time.Now().Before(deadline) {
				return os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(time.Until(deadline))
			timeout = timer.C
		}
		var err error
		select {
		case c.out <- p:
		case <-c.ctx.Done():
			err = net.ErrClosed
		case <-c.closing:
			err = net.ErrClosed
		case <-timeout:
			continue
		case <-changed:
			if timer != nil {
				timer.Stop()
			}
			continue
		}
		if timer != nil {
			timer.Stop()
		}
		return err
	}
}

func (c *delayedConn) Write(body []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	n := 0
	for len(body) > 0 {
		size := min(len(body), 16<<10)
		p := packet{body: append([]byte(nil), body[:size]...), ready: c.network.Schedule(size, true)}
		c.network.enqueued(size)
		c.pending.Add(int64(size))
		if err := c.enqueue(p); err != nil {
			c.network.queued.Add(-int64(size))
			c.pending.Add(-int64(size))
			return n, err
		}
		n += size
		body = body[size:]
	}
	return n, nil
}
func (c *delayedConn) Close() error {
	c.once.Do(func() {
		close(c.closing)
		c.writeMu.Lock()
		defer c.writeMu.Unlock()
		deadline := time.NewTimer(2 * time.Second)
		defer deadline.Stop()
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
	drain:
		for c.pending.Load() > 0 {
			select {
			case <-c.ctx.Done():
				break drain
			case <-deadline.C:
				break drain
			case <-tick.C:
			}
		}
		c.cancel()
		c.Conn.Close()
	})
	return nil
}
func (c *delayedConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	c.rd, c.wd = t, t
	close(c.changed)
	c.changed = make(chan struct{})
	c.mu.Unlock()
	return c.Conn.SetReadDeadline(t)
}
func (c *delayedConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.rd = t
	close(c.changed)
	c.changed = make(chan struct{})
	c.mu.Unlock()
	return c.Conn.SetReadDeadline(t)
}
func (c *delayedConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.wd = t
	close(c.changed)
	c.changed = make(chan struct{})
	c.mu.Unlock()
	return nil
}

type shapedListener struct {
	net.Listener
	ctx     context.Context
	network *Link
}

func (l shapedListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return shape(l.ctx, conn, l.network), nil
}

// Listen keeps the real TCP and TLS endpoints. Packets are timestamped
// on entry so a window of data can propagate in one trip.
func (l *Link) Listen(ctx context.Context, ln net.Listener) net.Listener {
	return shapedListener{ln, ctx, l}
}
