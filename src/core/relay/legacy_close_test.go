package relay

import (
	"errors"
	"io"
	"net"
	"syscall"
	"testing"
	"time"
)

type brokenFinalWindow struct {
	net.Conn
	drain chan struct{}
}

func (b *brokenFinalWindow) Write(p []byte) (int, error) {
	if len(p) == 5 && p[0] == relayWindow {
		return 0, syscall.EPIPE
	}
	return b.Conn.Write(p)
}

func (b *brokenFinalWindow) SetReadDeadline(deadline time.Time) error {
	err := b.Conn.SetReadDeadline(deadline)
	close(b.drain)
	return err
}

func TestLegacyFinalWindowRace(t *testing.T) {
	for _, fin := range []bool{true, false} {
		a, b := net.Pipe()
		socket := &brokenFinalWindow{a, make(chan struct{})}
		c := newCreditConn(socket)
		defer c.Close()
		defer b.Close()
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		_ = b.SetDeadline(time.Now().Add(4 * time.Second))
		go func() {
			var h [5]byte
			_, _ = io.ReadFull(b, h[:])
		}()
		if err := c.CloseWrite(); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Write([]byte{relayData, 0, 0, 0, 1, 'a'}); err != nil {
			t.Fatal(err)
		}
		var first [1]byte
		if _, err := io.ReadFull(c, first[:]); err != nil || first[0] != 'a' {
			t.Fatal("first byte", err)
		}
		select {
		case <-socket.drain:
		case <-time.After(2 * time.Second):
			t.Fatal("did not bound final WINDOW drain")
		}
		if _, err := b.Write([]byte{relayData, 0, 0, 0, 1, 'b'}); err != nil {
			t.Fatal(err)
		}
		if fin {
			if _, err := b.Write([]byte{relayFIN, 0, 0, 0, 0}); err != nil {
				t.Fatal(err)
			}
		}
		b.Close()
		rest, err := io.ReadAll(c)
		if string(rest) != "b" || (fin && err != nil) || (!fin && !errors.Is(err, io.ErrUnexpectedEOF)) {
			t.Fatalf("fin=%v tail=%q error=%v", fin, rest, err)
		}
	}
}
