package datagram

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestFramingBoundsAndTruncation(t *testing.T) {
	buf := make([]byte, maxPayload+2)
	for _, n := range []int{1, 512, 1400, maxPayload} {
		payload := bytes.Repeat([]byte{74}, n)
		var wire, reply bytes.Buffer
		if _, err := transfer(bytes.NewReader(payload), &wire, buf, true, true); err != nil {
			t.Fatal(err)
		}
		if wire.Len() != n+2 || int(binary.BigEndian.Uint16(wire.Bytes())) != n {
			t.Fatal("frame size")
		}
		if _, err := transfer(&wire, &reply, buf, true, false); err != nil || !bytes.Equal(reply.Bytes(), payload) {
			t.Fatal(n, err)
		}
	}
	for _, raw := range [][]byte{{0}, {0, 12, 4}, {255, 255}} {
		if _, err := transfer(bytes.NewReader(raw), io.Discard, buf, true, false); err == nil {
			t.Fatal("accepted invalid frame")
		}
	}
}
func TestNoMarkerResolutionOrPrivateDestination(t *testing.T) {
	for _, s := range []string{"bad", "name.udp.itom.invalid:53", "127.0.0.1.udp.itom.invalid:53", "10.0.4.5.udp.itom.invalid:7", "169.254.1.1.udp.itom.invalid:9", "203.0.113.4.udp.itom.invalid:0", "224.2.3.4.udp.itom.invalid:32"} {
		if _, err := Open(t.Context(), s, func(context.Context, string, string) (net.Conn, error) {
			t.Error("dialed", s)
			return nil, net.ErrClosed
		}); err == nil {
			t.Error("accepted", s)
		}
	}
}
func TestCancellationJoinsBothDirections(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	a, b := net.Pipe()
	defer a.Close()
	c, d := net.Pipe()
	defer d.Close()
	done := make(chan struct{})
	go func() { defer close(done); Bridge(ctx, b, c, true, nil) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked on cancellation")
	}
	for _, conn := range []net.Conn{a, d} {
		if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
	}
}
