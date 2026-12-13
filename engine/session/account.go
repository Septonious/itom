package session

import "context"

// AccountLease groups all four connection roles at one endpoint. Only
// the owning scheduler releases it, after all workers and sockets join.
// The shared context permits stopping just this account without rotating
// the other accounts of the same session.
type AccountLease struct {
	started bool // protected by the lifecycle mutex
	cancel  context.CancelFunc
	roles   [DataWriter + 1]Lease
}

func (g *AccountLease) Context() context.Context { return g.roles[0].ctx }
func (g *AccountLease) Epoch() uint64            { return g.roles[0].epoch }

// AcquireAccount is atomic with single-role acquisition, rotation and
// shutdown. A partial conflict leaves every unoccupied role untouched.
func (s *Lifecycle) AcquireAccount(epoch uint64, account string) (*AccountLease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.activeLocked(epoch); err != nil {
		return nil, err
	}
	if !s.allowed[account] {
		return nil, ErrOwner
	}
	for role := ControlReader; role <= DataWriter; role++ {
		if s.roles[key{account, role}] != nil {
			return nil, ErrOwner
		}
	}
	g := new(AccountLease)
	ctx, cancel := context.WithCancel(s.ctx)
	g.cancel = cancel
	for i := range g.roles {
		k := key{account, Role(i)}
		g.roles[i] = Lease{life: s, k: k, epoch: epoch, ctx: ctx, cancel: cancel}
		s.roles[k] = &g.roles[i]
	}
	return g, nil
}

// CurrentAccount is a point-in-time check. Cancellation revokes use but
// cannot serve as an acknowledgement that workers have joined.
func (s *Lifecycle) CurrentAccount(g *AccountLease) bool {
	if g == nil || g.roles[0].life != s {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.currentAccountLocked(g)
}

func (s *Lifecycle) currentAccountLocked(g *AccountLease) bool {
	return s.activeLocked(g.Epoch()) == nil && g.Context().Err() == nil && s.roles[g.roles[0].k] == &g.roles[0]
}

func (g *AccountLease) Stop() {
	if g != nil && g.cancel != nil {
		g.cancel()
	}
}

func (g *AccountLease) Release() {
	if g == nil || g.roles[0].life == nil {
		return
	}
	g.Stop()
	s := g.roles[0].life
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.roles[g.roles[0].k] != &g.roles[0] {
		return
	}
	for i := range g.roles {
		delete(s.roles, g.roles[i].k)
	}
	s.observeParentLocked()
	s.signalDrained()
}
