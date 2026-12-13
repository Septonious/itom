package relay

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"itom.local/mailstream"
)

func TestRC5ExportedPairingUsesPinnedExitIdentity(t *testing.T) {
	ln, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg, err := SetAddresses(Config{}, ln.LocalAddr().String(), ln.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	public, err := Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if public.ExitSeed != "" || public.ExitPublic != cfg.ExitPublic || public.Version != 2 {
		t.Fatal("invalid public invitation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan error, 1)
	go func() { done <- ServeWithDial(ctx, cfg, ln, (&net.Dialer{}).DialContext) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	d, err := New(public)
	if err != nil {
		t.Fatal(err)
	}
	target := testTarget(t)
	c, err := d.Connect(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	public.ExitPublic = strings.Repeat("12", 32)
	d, err = New(public)
	if err != nil {
		t.Fatal(err)
	}
	c, err = d.Connect(ctx, target)
	if c != nil {
		c.Close()
		t.Fatal("incorrect pinned identity accepted")
	}
	if !errors.Is(err, mailstream.ErrExitRelayTLS) {
		t.Fatalf("unexpected result %v", err)
	}
}

func TestRC5PairedExitRejectsFallbackConfiguration(t *testing.T) {
	cfg, err := SetAddresses(Config{}, "127.0.0.1:1", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	public, err := Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	public.DirectFallback = &yes
	if d, err := New(public); err == nil || d != nil {
		t.Fatal("paired fallback was accepted")
	}
}

func TestRC5TargetFailureDoesNotPoisonOtherDestinations(t *testing.T) {
	ln, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg, err := SetAddresses(Config{}, ln.LocalAddr().String(), ln.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	target := testTarget(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan error, 1)
	go func() {
		done <- ServeWithDial(ctx, cfg, ln, func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != target {
				return nil, mailstream.ErrExitPolicy
			}
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	public, err := Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(public)
	if err != nil {
		t.Fatal(err)
	}
	direct := func(context.Context, string) (net.Conn, error) { t.Fatal("paired route bypass"); return nil, nil }
	for range 4 {
		if c, err := d.Dial(ctx, "example.invalid:443", direct); c != nil || !errors.Is(err, mailstream.ErrExitPolicy) {
			t.Fatalf("denial %v %v", c, err)
		}
		c, err := d.Dial(ctx, target, direct)
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	if d.NegotiationCounts()["exit_unavailable_transitions"] != 0 {
		t.Fatal("target denial caused outage")
	}
}
