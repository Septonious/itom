package session

import (
	"errors"
	"sync"
)

var ErrCredit = errors.New("insufficient application receive credit")
var ErrProgress = errors.New("invalid send progress observation")

// SendCredit is a local fixed-window reference ledger. It distinguishes
// reservation, contiguous publication, cumulative mailbox receipt, and actual
// peer application consumption. It does not own I/O, retries or encryption.
// A reservation is never silently rolled back after an uncertain publication.
// The production owner must authenticate progress and fence it by session epoch.
type SendCredit struct {
	mu                                          sync.Mutex
	window, next, published, received, consumed uint64
	reset                                       bool
}

func NewSendCredit(window uint64) (*SendCredit, error) {
	if window == 0 || window > 64<<20 {
		return nil, ErrWindow
	}
	return &SendCredit{window: window}, nil
}

// Reserve returns a unique absolute offset only within the application window.
// Mailbox delivery alone never expands this window.
func (s *SendCredit) Reserve(n uint64) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reset {
		return 0, ErrReset
	}
	if n == 0 || n > ^uint64(0)-s.next {
		return 0, ErrWindow
	}
	if n > s.window-(s.next-s.consumed) {
		return 0, ErrCredit
	}
	at := s.next
	s.next += n
	return at, nil
}

// Published records the contiguous prefix actually admitted for publication.
// Out-of-order physical publications must be reconciled by the owning layer
// before it advances this cumulative frontier.
func (s *SendCredit) Published(end uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reset {
		return ErrReset
	}
	if end > s.next {
		return ErrProgress
	}
	s.published = max(s.published, end)
	return nil
}

// Received records a cumulative mailbox receipt. This is useful for reliable
// storage bookkeeping but never returns application capacity.
func (s *SendCredit) Received(end uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reset {
		return ErrReset
	}
	if end > s.published {
		return ErrProgress
	}
	s.received = max(s.received, end)
	return nil
}

// Consumed records peer application consumption. Consumption may be reported
// before the mailbox receipt arrives; both frontiers remain independently
// monotonic and are bounded by the contiguous publication frontier.
func (s *SendCredit) Consumed(end uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reset {
		return ErrReset
	}
	if end > s.published {
		return ErrProgress
	}
	s.consumed = max(s.consumed, end)
	return nil
}
func (s *SendCredit) Reset() { s.mu.Lock(); defer s.mu.Unlock(); s.reset = true }

type SendStatus struct {
	Reserved, Published, Received, Consumed, Available uint64
	Reset                                              bool
}

func (s *SendCredit) Status() SendStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Credit cannot extend beyond the representable absolute byte offset.
	available := min(s.window-(s.next-s.consumed), ^uint64(0)-s.next)
	if s.reset {
		available = 0
	}
	return SendStatus{s.next, s.published, s.received, s.consumed, available, s.reset}
}
