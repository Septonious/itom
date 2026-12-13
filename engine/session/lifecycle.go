// Package session contains local resource lifecycle contracts for the new
// engine. It does not implement authentication or application forwarding.
package session

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrClosed   = errors.New("session closing or closed")
	ErrStale    = errors.New("stale session epoch")
	ErrDraining = errors.New("previous session epoch is draining")
	ErrOwner    = errors.New("invalid or already-owned connection role")
)

type Role uint8

const (
	ControlReader Role = iota
	ControlWriter
	DataReader
	DataWriter
)

type State uint8

const (
	Active State = iota
	Draining
	Closing
	Closed
)

type key struct {
	account string
	role    Role
}

// Lifecycle owns local connection-role leases for one already-authorized
// session. Account identifiers here are local resource IDs, not credentials.
// A lease holder must stop its I/O, join its workers, then call Release.
// No replacement epoch is admitted until all previous holders acknowledge.
// The owner, not the lifecycle, decides which accounts should be active.
type Lifecycle struct {
	mu      sync.Mutex
	parent  context.Context
	ctx     context.Context
	cancel  context.CancelFunc
	epoch   uint64
	state   State
	allowed map[string]bool
	roles   map[key]*Lease
	drained chan struct{}
}

type Lease struct {
	life   *Lifecycle
	k      key
	epoch  uint64
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
}

func (l *Lease) Context() context.Context { return l.ctx }
func (l *Lease) Epoch() uint64            { return l.epoch }

func NewLifecycle(parent context.Context, accounts []string) (*Lifecycle, error) {
	if parent == nil || parent.Err() != nil || len(accounts) < 1 || len(accounts) > 20 {
		return nil, ErrOwner
	}
	allowed := map[string]bool{}
	for _, a := range accounts {
		if a == "" || len(a) > 256 || allowed[a] {
			return nil, ErrOwner
		}
		allowed[a] = true
	}
	ctx, cancel := context.WithCancel(parent)
	return &Lifecycle{parent: parent, ctx: ctx, cancel: cancel, epoch: 1, state: Active, allowed: allowed, roles: map[key]*Lease{}}, nil
}

// Acquire admits one of the four roles on a configured account. A stale
// caller cannot create an owner in a newer epoch.
func (s *Lifecycle) Acquire(epoch uint64, account string, role Role) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.activeLocked(epoch); err != nil {
		return nil, err
	}
	k := key{account, role}
	if role > DataWriter || !s.allowed[account] || s.roles[k] != nil {
		return nil, ErrOwner
	}
	ctx, cancel := context.WithCancel(s.ctx)
	l := &Lease{life: s, k: k, epoch: epoch, ctx: ctx, cancel: cancel}
	s.roles[k] = l
	return l, nil
}

func (s *Lifecycle) activeLocked(epoch uint64) error {
	s.observeParentLocked()
	if s.state >= Closing {
		return ErrClosed
	}
	if epoch != s.epoch {
		return ErrStale
	}
	if s.state != Active {
		return ErrDraining
	}
	return nil
}

// Current verifies local ownership and epoch before a caller uses a lease's
// observation. For atomic check-and-apply, consumers must serialize that
// operation with their own owner loop; Current is a point-in-time check.
func (s *Lifecycle) Current(l *Lease) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observeParentLocked()
	return l != nil && l.life == s && s.state == Active && s.parent.Err() == nil && l.epoch == s.epoch && s.roles[l.k] == l && l.ctx.Err() == nil
}

// Release is an acknowledgement that all work under this lease has joined.
// Calling it early violates the owner contract. Repeated acknowledgements
// cannot release a replacement owner.
func (l *Lease) Release() {
	if l == nil || l.life == nil {
		return
	}
	l.once.Do(func() {
		l.cancel()
		s := l.life
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.roles[l.k] == l {
			delete(s.roles, l.k)
		}
		s.observeParentLocked()
		s.signalDrained()
	})
}

func (s *Lifecycle) signalDrained() {
	if s.state != Active && len(s.roles) == 0 && s.drained != nil {
		select {
		case <-s.drained:
		default:
			close(s.drained)
		}
	}
}
func (s *Lifecycle) beginDrain(next State) {
	if s.state == Active {
		s.drained = make(chan struct{})
		s.state = next
		s.cancel()
		s.signalDrained()
	} else if next == Closing && s.state == Draining {
		s.state = Closing
		s.signalDrained()
	}
}

// observeParentLocked fences a cancelled parent without spawning a watcher.
// Closing still requires an explicit Close acknowledgement after all holders join.
func (s *Lifecycle) observeParentLocked() {
	if s.parent.Err() != nil {
		s.beginDrain(Closing)
	}
}

// Advance cancels the exact old epoch, waits for all its owners, and then
// creates a new generation. A timeout leaves the session fenced/draining.
// A retry with the same expected epoch may complete the drain. A concurrent
// caller that already advanced the epoch cannot cause a second increment.
func (s *Lifecycle) Advance(ctx context.Context, expected uint64) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.observeParentLocked()
	if s.state >= Closing {
		s.mu.Unlock()
		return 0, ErrClosed
	}
	if s.epoch != expected {
		s.mu.Unlock()
		return 0, ErrStale
	}
	if s.epoch == ^uint64(0) {
		s.beginDrain(Closing)
		s.mu.Unlock()
		return 0, ErrClosed
	}
	s.beginDrain(Draining)
	done := s.drained
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.parent.Done():
		s.mu.Lock()
		s.observeParentLocked()
		s.mu.Unlock()
		return 0, ErrClosed
	case <-done:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observeParentLocked()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if s.state >= Closing {
		return 0, ErrClosed
	}
	if s.epoch != expected || s.state != Draining {
		return 0, ErrStale
	}
	s.epoch++
	s.ctx, s.cancel = context.WithCancel(s.parent)
	s.drained = nil
	s.state = Active
	return s.epoch, nil
}

// Close fences all roles immediately, and joins their acknowledgements. A
// timeout never marks unjoined resources closed; callers can retry Close.
func (s *Lifecycle) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.state == Closed {
		s.mu.Unlock()
		return nil
	}
	s.beginDrain(Closing)
	done := s.drained
	s.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = Closed
	return nil
}

type Status struct {
	Epoch  uint64
	State  State
	Owners int
}

func (s *Lifecycle) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observeParentLocked()
	return Status{s.epoch, s.state, len(s.roles)}
}
