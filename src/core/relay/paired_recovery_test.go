package relay

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"itom.local/mailstream"
)

func TestPairedExitClassifiesDialAndCooldownAndRecovers(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	cfg, err := SetAddresses(Config{}, addr, addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg.TimeoutMS, cfg.RetrySeconds = 500, 15
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	target := testTarget(t)
	direct := func(context.Context, string) (net.Conn, error) {
		t.Error("paired exit bypassed")
		return nil, errors.New("unexpected direct")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := d.Dial(ctx, target, direct)
	if c != nil || !errors.Is(err, mailstream.ErrExitRelayDial) {
		t.Fatalf("physical dial: %v %v", c, err)
	}
	if remaining := time.Until(d.retry); remaining <= 0 || remaining > 1250*time.Millisecond {
		t.Fatalf("first recovery window: %v", remaining)
	}
	for range 10 {
		c, err = d.Dial(ctx, target, direct)
		if c != nil || !errors.Is(err, mailstream.ErrExitRelayCooldown) {
			t.Fatalf("cooldown: %v %v", c, err)
		}
	}
	if d.NegotiationCounts()["exit_unavailable_transitions"] != 1 || d.NegotiationCounts()["direct_fallback_attempts"] != 0 {
		t.Fatal("incorrect accounting")
	}
	ln, err = net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- ServeWithDial(ctx, cfg, ln, (&net.Dialer{}).DialContext) }()
	defer func() { cancel(); <-done }()
	d.mu.Lock()
	d.retry = time.Now().Add(-time.Millisecond)
	d.mu.Unlock()
	c, err = d.Dial(ctx, target, direct)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if !d.retry.IsZero() || d.dialFailures != 0 || d.probing {
		t.Fatal("recovery did not reset state")
	}
}

func TestPairedExitRecoveryBackoffBounded(t *testing.T) {
	d := &Dialer{cfg: Config{Version: 2, RetrySeconds: 15}}
	for i := 0; i < 12; i++ {
		base := min(15*time.Second, time.Second<<min(i, 9))
		delay := d.retryDelay(mailstream.ErrExitRelayDial)
		if delay < base || delay > min(15*time.Second, base+base/4) {
			t.Fatalf("attempt %d: %v", i, delay)
		}
	}
	if got := d.retryDelay(mailstream.ErrExitRelayTLS); got != 15*time.Second || d.dialFailures != 0 {
		t.Fatal("TLS cooldown changed")
	}
	d.cfg.Version = 0
	if got := d.retryDelay(mailstream.ErrExitRelayDial); got != 15*time.Second {
		t.Fatal("legacy cooldown changed")
	}
}

func TestPairedExitPreservesTLSFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	cfg, err := SetAddresses(Config{}, addr, addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg.TimeoutMS = 500
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, e := ln.Accept()
		if e == nil {
			c.Close()
		}
	}()
	c, err := d.Dial(context.Background(), "example.com:443", func(context.Context, string) (net.Conn, error) {
		t.Error("unexpected direct")
		return nil, errors.New("direct")
	})
	<-done
	if c != nil || !errors.Is(err, mailstream.ErrExitRelayTLS) {
		t.Fatalf("TLS failure became %v %v", c, err)
	}
	if d.dialFailures != 0 {
		t.Fatal("TLS failure entered dial backoff")
	}
}

// A recovery generation admits only one physical attempt, even under a
// concurrent OPEN burst. The other streams fail closed with the cooldown code.
func TestPairedExitSingleRecoveryProbe(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	cfg, err := SetAddresses(Config{}, addr, addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg.TimeoutMS = 2000
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d.retry = time.Now().Add(-time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	direct := func(context.Context, string) (net.Conn, error) {
		t.Error("unexpected direct")
		return nil, errors.New("direct")
	}
	result := make(chan error, 1)
	go func() {
		c, e := d.Dial(ctx, "example.com:443", direct)
		if c != nil {
			c.Close()
		}
		result <- e
	}()
	if err := ln.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for range 10 {
		other, e := d.Dial(ctx, "example.com:443", direct)
		if other != nil || !errors.Is(e, mailstream.ErrExitRelayCooldown) {
			t.Fatalf("unexpected parallel probe: %v %v", other, e)
		}
	}
	c.Close()
	select {
	case e := <-result:
		if !errors.Is(e, mailstream.ErrExitRelayTLS) {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if d.probing || d.retry.IsZero() {
		t.Fatal("recovery generation not closed")
	}
}
