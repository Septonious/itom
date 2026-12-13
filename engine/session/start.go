package session

import (
	"context"
	"sync"
	"sync/atomic"
)

// StartRoles runs bounded setup once on a live account lease and joins
// every callback before returning. Each callback owns a different role,
// must honor cancellation and must not publish readiness. The caller owns
// all successful resources, even on partial failure. It must close them
// before Release. A failed lease stays charged and cannot be restarted.
func (g *AccountLease) StartRoles(parallel int, open func(context.Context, Role) error) error {
	if g == nil || g.roles[0].life == nil || open == nil || parallel < 1 || parallel > len(g.roles) {
		return ErrOwner
	}
	s := g.roles[0].life
	s.mu.Lock()
	if g.started || !s.currentAccountLocked(g) {
		s.mu.Unlock()
		return ErrOwner
	}
	g.started = true
	s.mu.Unlock()

	ctx := g.Context()
	var next atomic.Uint32
	var failed sync.Once
	var first error
	work := func() {
		for ctx.Err() == nil {
			index := next.Add(1) - 1
			if index >= uint32(len(g.roles)) {
				return
			}
			if err := open(ctx, Role(index)); err != nil {
				failed.Do(func() {
					first = err
					g.Stop()
				})
				return
			}
		}
	}
	var wg sync.WaitGroup
	for i := 1; i < parallel; i++ {
		wg.Go(work)
	}
	work()
	wg.Wait()
	if first != nil {
		return first
	}
	return ctx.Err()
}
