package core

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestEmbeddedWirePacerSharedCeiling(t *testing.T) {
	var p wirePacer
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	const n = 8
	const qps = 20
	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Go(func() { errs <- p.wait(ctx, ctx, qps) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	// The first admission is immediate; the rest must be spaced.
	if elapsed := time.Since(start); elapsed < time.Duration(n-1)*time.Second/qps {
		t.Fatalf("shared ceiling bypassed: %v", elapsed)
	}
}

func TestEmbeddedWirePacerCancellationIsLocal(t *testing.T) {
	var p wirePacer
	lifetime, cancelLifetime := context.WithCancel(context.Background())
	defer cancelLifetime()
	if err := p.wait(lifetime, lifetime, 1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(lifetime, 10*time.Millisecond)
	defer cancel()
	err := p.wait(ctx, lifetime, 1)
	if !errors.Is(err, errLocalDNSPacing) {
		t.Fatalf("expected local admission cancellation, got %v", err)
	}
	var c Client
	c.recordFailure(err)
	if c.timeouts.Load() != 0 || c.socketErrors.Load() != 0 {
		t.Fatal("local pacing polluted resolver failure counters")
	}
}
