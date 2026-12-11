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
	mu   sync.Mutex
	last time.Time
}

func (p *wirePacer) wait(ctx, lifetime context.Context, qps int) error {
	return p.waitRate(ctx, lifetime, func() int { return qps })
}

func (p *wirePacer) waitRate(ctx, lifetime context.Context, rate func() int) error {
	for {
		if ctx.Err() != nil || lifetime.Err() != nil {
			return errLocalDNSPacing
		}
		p.mu.Lock()
		now := time.Now()
		qps := rate()
		if qps <= 0 {
			p.mu.Unlock()
			return nil
		}
		next := p.last.Add(time.Second / time.Duration(qps))
		if !now.Before(next) {
			p.last = now
			p.mu.Unlock()
			return nil
		}
		wait := next.Sub(now)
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
