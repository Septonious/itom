package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"itom.local/core/relay"
	"itom.local/qualification/internal/propagation"
)

// A refused target immediately before an opening wave must not suppress
// the healthy, paired relay for the next 15 seconds.
func TestDelayedExitRefusalKeepsRelayAvailable(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg, err := relay.SetAddresses(relay.Config{}, ln.Addr().String(), ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	export, err := relay.Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d, err := relay.New(export)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	link := propagation.Link{Schedule: func(int, bool) time.Time { return time.Now().Add(10500 * time.Microsecond) }}
	go func() { done <- relay.ServeWithDial(ctx, cfg, link.Listen(ctx, ln), fixtureTargets{}.dial) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	direct := func(context.Context, string) (net.Conn, error) { t.Fatal("unexpected fallback"); return nil, nil }
	if c, err := d.Dial(ctx, "fixture.invalid:443", direct); c != nil || !errors.Is(err, relay.ErrTarget) {
		t.Fatalf("denied target: %v", err)
	}
	c, err := d.Dial(ctx, relay.RTTTarget, direct)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if d.NegotiationCounts()["exit_unavailable_transitions"] != 0 {
		t.Fatal("refusal triggered an outage")
	}
}
