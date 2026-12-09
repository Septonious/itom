package core

import (
	"context"
	"errors"
	"sync"
	"time"
)

// The embedded hybrid transport is an auxiliary carrier. This limiter charges
// every attempted physical DNS write, including discovery, idle reads, hedges,
// retries and TCP fallback. A rate is a ceiling, not a throughput estimate.
var errLocalDNSPacing = errors.New("local DNS wire pacing canceled")

type wirePacer struct {
	mu sync.Mutex
	next time.Time
}

func (p *wirePacer) wait(ctx, lifetime context.Context, qps int) error {
	if qps <= 0 {
		return ctx.Err()
	}
	interval := time.Second / time.Duration(qps)
	for {
		if ctx.Err() != nil || lifetime.Err() != nil {
			return errLocalDNSPacing
		}
		p.mu.Lock()
		now := time.Now()
		if !now.Before(p.next) {
			p.next = now.Add(interval)
			p.mu.Unlock()
			return nil
		}
		wait := p.next.Sub(now)
		p.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return errLocalDNSPacing
		case <-lifetime.Done():
			timer.Stop()
			return errLocalDNSPacing
		}
	}
}
