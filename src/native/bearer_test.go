package mobile

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// Simulate Wi-Fi -> mobile during the resolver race, with a second lookup
// sharing the owner. A retiring owner cannot repopulate either cache.
func TestBearerHandoffRotatesAddressesAndInflightQuestions(t *testing.T) {
	var phase atomic.Int32
	endpoint := udpResolver(t, func(q []byte) []byte { return dnsReply(t, q) })
	var calls atomic.Uint64
	r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, network, _ string) (net.Conn, error) {
		if phase.Load() == 1 {
			calls.Add(1)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return (&net.Dialer{}).DialContext(ctx, network, endpoint)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	raw, _ := dnsQuestion("before.test")
	if _, err := r.resolve(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.cached("before.test"); !ok {
		t.Fatal("cold fixture")
	}
	old := r.currentBearer()
	phase.Store(1)
	during, _ := dnsQuestion("during.test")
	done := make(chan error, 2)
	for range 2 {
		go func() { _, e := r.resolve(ctx, during); done <- e }()
	}
	waitDNSCount(t, &calls, 2)
	waitDNSCount(t, &r.sharedQueries, 1)
	phase.Store(2)
	c := &Client{pool: &rebindFake{}, resolver: r, rebindRequests: make(chan struct{}, 1)}
	c.RebindNetwork()
	if c.admissionPool() != nil || c.LiveRTT() != 0 || c.currentPool() == nil {
		t.Fatal("retiring pool visible for new work or lost to cleanup")
	}
	for range 2 {
		select {
		case e := <-done:
			if e != nil {
				t.Fatal(e)
			}
		case <-ctx.Done():
			t.Fatal("waiter did not finish")
		}
	}
	r.rememberOn(dnsReply(t, raw), old)
	if _, ok := r.cached("before.test"); ok {
		t.Fatal("stale answer crossed handoff")
	}
	if _, ok := r.cached("during.test"); !ok {
		t.Fatal("new owner lost answer")
	}
	if len(r.queries) != 0 || len(r.answers.entries) != 1 || r.cacheMisses.Load() != 3 || r.fallbackActive.Load() != 0 {
		t.Fatal("pending, cache or fallback changed", len(r.queries), len(r.answers.entries), r.cacheMisses.Load())
	}
	for range 100 {
		c.RebindNetwork()
	}
	if len(c.rebindRequests) != 1 || len(r.answers.entries) != 0 || len(r.cache) != 0 {
		t.Fatal("flapping bearer leaked work")
	}
}

func TestBearerHandoffCannotTriggerUnrequestedFallback(t *testing.T) {
	settings := defaultDNSSettings()
	settings.ITOMFallback = true
	var entered atomic.Uint64
	r, err := newDNSResolver(settings, func(ctx context.Context, _, _ string) (net.Conn, error) {
		entered.Add(1)
		<-ctx.Done()
		return nil, ctx.Err()
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := dnsQuestion("switch.test")
	done := make(chan error, 1)
	go func() { _, err := r.exchange(t.Context(), raw); done <- err }()
	waitDNSCount(t, &entered, 2)
	r.changeNetwork()
	if err := <-done; err == nil || r.fallbackActive.Load() != 0 {
		t.Fatal("handoff latched fallback")
	}
	if r.fallbackAttempts.Load() != 0 {
		t.Fatal("canceled bearer attempted mail fallback")
	}
}
