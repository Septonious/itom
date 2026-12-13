package relay

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// All targets are dispatched to local fixtures. There is deliberately no
// TCP listener on the exit port, even when forwarding a TCP connection.
func udpFixture(t *testing.T, dial targetDial, limit int) *Dialer {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := SetAddresses(Config{}, pc.LocalAddr().String(), pc.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConnections = limit
	pub, err := Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(pub)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- ServeWithDial(ctx, cfg, pc, dial) }()
	t.Cleanup(func() {
		d.Close()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(4 * time.Second):
			t.Error("exit shutdown blocked")
		}
	})
	return d
}

func TestQUICDatagramBoundariesAndIsolation(t *testing.T) {
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, e := socket.ReadFrom(buf)
			if e != nil {
				return
			}
			if _, e = socket.WriteTo(buf[:n], addr); e != nil {
				return
			}
		}
	}()
	var udpDials atomic.Int32
	d := udpFixture(t, func(ctx context.Context, network, target string) (net.Conn, error) {
		if network != "udp" || target != "203.0.113.5:7777" {
			t.Error("incorrect origin", network, target)
			return nil, ErrTarget
		}
		udpDials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, "udp4", socket.LocalAddr().String())
	}, 8)
	open := func() net.Conn {
		c, err := d.Connect(t.Context(), "203.0.113.5.udp.itom.invalid:7777")
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		return c
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	exchange := func(c net.Conn, n int, tag byte) {
		t.Helper()
		frame := append(binary.BigEndian.AppendUint16(nil, uint16(n)), bytes.Repeat([]byte{tag}, n)...)
		// Split length prefix and body across the stream API.
		if _, err := c.Write(frame[:1]); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Write(frame[1:]); err != nil {
			t.Fatal(err)
		}
		reply := make([]byte, len(frame))
		if _, err := io.ReadFull(c, reply); err != nil || !bytes.Equal(frame, reply) {
			t.Fatal(n, err)
		}
	}
	for _, n := range []int{1, 1000, 4096, 65507, 128} {
		exchange(a, n, 3)
		exchange(b, n, 7)
	}
	a.Close()
	exchange(b, 512, 8)
	if udpDials.Load() != 2 || d.handshakes.Load() != 1 {
		t.Fatal(udpDials.Load(), d.NegotiationCounts())
	}
}

func TestQUICReadAheadAndIndependentProgress(t *testing.T) {
	// Stop an origin from reading. Verify that only its own stream runs out
	// of receive credit, and a second stream can complete in both directions.
	block, release := net.Pipe()
	defer release.Close()
	d := udpFixture(t, func(ctx context.Context, network, target string) (net.Conn, error) {
		if target == "hold.test:1" {
			return block, nil
		}
		return (&net.Dialer{}).DialContext(ctx, network, target)
	}, 8)
	stalled, err := d.Connect(t.Context(), "hold.test:1")
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	stalled.SetWriteDeadline(time.Now().Add(180 * time.Millisecond))
	n, err := stalled.Write(make([]byte, 4*streamWindow))
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() || n == 0 || n > streamWindow+(96<<10) {
		t.Fatalf("unread stream wrote %d err %v", n, err)
	}
	testReplyAfterFIN(t, d)
	if d.handshakes.Load() != 1 {
		t.Fatal("second connection created")
	}
}
func testReplyAfterFIN(t *testing.T, d *Dialer) {
	t.Helper()
	origin, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	payload := bytes.Repeat([]byte("half close"), 150000)
	go func() {
		c, e := origin.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(6 * time.Second))
		body, e := io.ReadAll(io.LimitReader(c, int64(len(payload)+1)))
		if e == nil && bytes.Equal(body, payload) {
			_, _ = c.Write(payload)
		}
	}()
	conn, err := d.Connect(t.Context(), origin.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(6 * time.Second))
	if _, err = conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err = conn.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(conn)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("truncated response %d %v", len(got), err)
	}
}

func TestQUICCanceledWaiterKeepsHealthyConnection(t *testing.T) {
	d := udpFixture(t, (&net.Dialer{}).DialContext, 1)
	hold, err := d.Connect(t.Context(), RTTTarget)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Millisecond)
	defer cancel()
	if c, e := d.Dial(ctx, RTTTarget, nil); c != nil || !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(c, e)
	}
	hold.Close()
	testReplyAfterFIN(t, d)
	if !d.retry.IsZero() || d.handshakes.Load() != 1 {
		t.Fatal("healthy exit entered recovery")
	}
}
