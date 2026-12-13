package relay

import (
	"context"
	"errors"
	"itom.local/mailstream"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRejectMismatchedQUICALPN(t *testing.T) {
	d, _ := testExit(t)
	d.tls.NextProtos = []string{"itom-exit/1"}
	if c, e := d.Connect(t.Context(), testTarget(t)); c != nil || !errors.Is(e, mailstream.ErrExitRelayTLS) {
		t.Fatal(c, e)
	}
}

func TestRC2TargetDenialPreservesPolicyNoFallback(t *testing.T) {
	ln, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	cfg := Config{Address: ln.LocalAddr().String(), Key: strings.Repeat("12", 32), TimeoutMS: 1000}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	done := make(chan error, 1)
	go func() {
		done <- ServeWithDial(ctx, cfg, ln, func(context.Context, string, string) (net.Conn, error) { return nil, mailstream.ErrExitPolicy })
	}()
	defer func() { cancel(); <-done }()
	d, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	direct := func(context.Context, string) (net.Conn, error) { t.Fatal("target denial bypassed"); return nil, nil }
	for range 2 {
		c, e := d.Dial(ctx, "example.com:443", direct)
		if c != nil || !errors.Is(e, ErrTarget) || !errors.Is(e, mailstream.ErrExitPolicy) {
			t.Fatal(c, e)
		}
	}
	if !d.retry.IsZero() {
		t.Fatal("target denial poisoned exit cooldown")
	}
}
