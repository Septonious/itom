package relay

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"itom.local/mailstream"
)

// QUIC's MAX_STREAM_DATA replaces the old second set of credit frames.
// Preserve the unread bound per direction, even on a fast origin. Reject
// unsolicited streams from the exit and never send a destination in 0-RTT.
const streamWindow = 512 << 10

// Eight stalled downloads alone can consume 4 MiB before a single byte is
// released. Keep an equal amount of connection credit for sibling streams.
// The 16 MiB connection ceiling and 512 KiB per-stream limit stay fixed.
const initialConnectionWindow = 2 * 8 * streamWindow

func transportConfig(incoming int64) *quic.Config {
	return &quic.Config{
		InitialStreamReceiveWindow: streamWindow, MaxStreamReceiveWindow: streamWindow,
		InitialConnectionReceiveWindow: initialConnectionWindow, MaxConnectionReceiveWindow: 16 << 20,
		MaxIncomingStreams: incoming, MaxIncomingUniStreams: -1,
		HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 90 * time.Second,
		EnableDatagrams: true,
	}
}

// This stream reset only rejects one OPEN when the exit's global
// destination budget is full. Existing streams and the route stay healthy.
const busyStream quic.StreamErrorCode = 2

type packetCounts struct {
	sent, oversize, discarded atomic.Uint64
}

type peer struct {
	packets *packetCounts
	conn    *quic.Conn
	mu      sync.Mutex
	flows   map[quic.StreamID]chan []byte
}

func newPeer(c *quic.Conn, packets *packetCounts) *peer {
	p := &peer{conn: c, packets: packets, flows: make(map[quic.StreamID]chan []byte)}
	go p.receiveDatagrams()
	return p
}

type attempt struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}
type peerPool struct {
	closed  bool
	mu      sync.Mutex
	current *peer
	dialing *attempt
}

// A cold OPEN burst needs a single handshake. Cancellation of one waiting
// stream does not close an established connection or other callers' streams.
func (d *Dialer) acquire(ctx context.Context) (*peer, error) {
	pool := &d.pool
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pool.mu.Lock()
		if pool.closed {
			pool.mu.Unlock()
			return nil, net.ErrClosed
		}
		if p := pool.current; p != nil && p.conn.Context().Err() == nil {
			pool.mu.Unlock()
			return p, nil
		}
		if a := pool.dialing; a != nil {
			pool.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-a.done:
				if a.err != nil {
					return nil, a.err
				}
				continue
			}
		}
		dialCtx, cancel := context.WithCancel(ctx)
		a := &attempt{done: make(chan struct{}), cancel: cancel}
		pool.dialing = a
		pool.mu.Unlock()
		p, err := d.connectPeer(dialCtx)
		cancel()
		pool.mu.Lock()
		if pool.closed {
			if p != nil {
				p.conn.CloseWithError(0, "")
			}
			p, err = nil, net.ErrClosed
		}
		pool.current = p
		pool.dialing = nil
		// Followers can elect a new owner after the original caller cancels.
		if ctx.Err() == nil {
			a.err = err
		}
		close(a.done)
		pool.mu.Unlock()
		return p, err
	}
}

func (d *Dialer) connectPeer(ctx context.Context) (*peer, error) {
	host, port, _ := net.SplitHostPort(d.cfg.Address)
	n, _ := strconv.Atoi(port)
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: resolve exit", mailstream.ErrExitRelayDial)
	}
	for i, ip := range ips {
		ip = ip.Unmap()
		network := "udp4"
		if ip.Is6() {
			network = "udp6"
		}
		sock, e := net.ListenUDP(network, nil)
		if e != nil {
			err = e
			continue
		}
		remote := &net.UDPAddr{IP: ip.AsSlice(), Zone: ip.Zone(), Port: n}
		// Reserve some setup time for a second address on dual-stack hosts.
		trial := ctx
		cancel := func() {}
		if deadline, ok := ctx.Deadline(); ok && i+1 < len(ips) {
			trial, cancel = context.WithTimeout(ctx, time.Until(deadline)/2)
		}
		c, e := quic.Dial(trial, sock, remote, d.tls, transportConfig(-1))
		cancel()
		if e != nil {
			sock.Close()
			var ne net.Error
			if !errors.Is(e, context.DeadlineExceeded) && !errors.Is(e, context.Canceled) && !(errors.As(e, &ne) && ne.Timeout()) {
				return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelayTLS, e)
			}
			err = e
			if ctx.Err() != nil {
				break
			}
			continue
		}
		context.AfterFunc(c.Context(), func() { sock.Close() })
		if !c.ConnectionState().SupportsDatagrams.Remote {
			c.CloseWithError(1, "datagrams required")
			return nil, mailstream.ErrExitRelaySetup
		}
		d.handshakes.Add(1)
		return newPeer(c, &d.packets), nil
	}
	return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelayDial, err)
}

// The owner calls Close once it no longer needs the entire route. Closing an
// individual destination never closes its siblings.
func (d *Dialer) Close() error {
	d.pool.mu.Lock()
	d.pool.closed = true
	if a := d.pool.dialing; a != nil {
		a.cancel()
	}
	p := d.pool.current
	d.pool.current = nil
	d.pool.mu.Unlock()
	if p != nil {
		return p.conn.CloseWithError(0, "")
	}
	return nil
}

// Adapt a QUIC stream to the tunnel's net.Conn and TCP half-close contract.
type streamConn struct {
	*quic.Stream
	peer    *peer
	writeMu sync.Mutex
	fin     bool
}

func (s *streamConn) LocalAddr() net.Addr  { return s.peer.conn.LocalAddr() }
func (s *streamConn) RemoteAddr() net.Addr { return s.peer.conn.RemoteAddr() }
func (s *streamConn) Write(b []byte) (int, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.fin {
		return 0, net.ErrClosed
	}
	return s.Stream.Write(b)
}
func (s *streamConn) CloseWrite() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.fin {
		return nil
	}
	s.fin = true
	return s.Stream.Close()
}
func (s *streamConn) Close() error {
	s.CancelRead(0)
	// Wake a concurrent blocked Write before taking the write lock.
	s.SetWriteDeadline(time.Now())
	return s.CloseWrite()
}
func (s *streamConn) abort() {
	s.CancelRead(1)
	s.SetWriteDeadline(time.Now())
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if !s.fin {
		s.fin = true
		s.CancelWrite(1)
	}
}

// IsTCPStream identifies an authenticated TCP byte stream. Datagram pipes and
// direct sockets keep their own read boundaries.
func IsTCPStream(conn net.Conn) bool {
	_, ok := conn.(*streamConn)
	return ok
}
