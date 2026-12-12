// Package conductor owns local admission policy. Only the scheduler calls it.
// It never performs I/O, grants accounts or changes application credit.
package conductor

import (
	"errors"
	"time"

	"itom.local/engine/estimate"
)

const (
	maxAccounts = 20
	slots       = 16 // independent per account and direction
	MinTick     = 250 * time.Millisecond
	MaxTick     = time.Second
)

var (
	ErrInput  = errors.New("invalid flight observation or clock")
	ErrEpoch  = errors.New("wrong flight generation")
	ErrBusy   = errors.New("flight budget exhausted")
	ErrTicket = errors.New("unknown or settled flight ticket")
)

// Config is fixed for a scheduler epoch. Accounts are already granted paths,
// indexed from zero. Byte limits refer to useful bytes per direction.
type Config struct {
	Accounts      int
	Unit, Ceiling uint64
	Target        time.Duration
}

type Ticket struct {
	owner       *Flight
	epoch, id   uint64
	dir         estimate.Direction
	path, index int
}
type pending struct {
	id, bytes uint64
	start     time.Duration
	signalled bool
}
type lane struct {
	work         [maxAccounts][slots]pending
	used, limit  uint64
	sample       Sample
	previousSlow bool
	nearTicks    int
	healthy      int
}
type Flight struct {
	cfg                  Config
	epoch, seq, revision uint64
	last, tick           time.Duration
	lanes                [2]lane
}

// NewFlight starts at the configured ceiling. Rebinding requires a new
// controller after joining the old owners. Tickets cannot cross instances.
func NewFlight(epoch uint64, at time.Duration, cfg Config) (*Flight, error) {
	if epoch == 0 || at < 0 || cfg.Accounts < 1 || cfg.Accounts > maxAccounts ||
		cfg.Unit == 0 || cfg.Unit > 64<<20 || cfg.Ceiling < cfg.Unit || cfg.Ceiling > uint64(cfg.Accounts)*slots*cfg.Unit ||
		cfg.Target <= 0 || cfg.Target > time.Minute {
		return nil, ErrInput
	}
	f := &Flight{cfg: cfg, epoch: epoch, last: at, tick: at}
	for i := range f.lanes {
		f.lanes[i].limit = cfg.Ceiling
	}
	return f, nil
}

// Begin reserves space before dispatch. ErrBusy leaves work with its caller.
// Retry only when a completion or a policy change can free space. All times
// are scheduler offsets on one monotonic clock, including callback processing.
func (f *Flight) Begin(epoch uint64, d estimate.Direction, path int, n uint64, at time.Duration) (Ticket, error) {
	if epoch != f.epoch {
		return Ticket{}, ErrEpoch
	}
	if d > estimate.Download || path < 0 || path >= f.cfg.Accounts || n == 0 || n > f.cfg.Unit || at < f.last || f.seq == ^uint64(0) {
		return Ticket{}, ErrInput
	}
	f.last = at
	l := &f.lanes[d]
	if l.used >= l.limit || n > l.limit-l.used {
		l.sample.Limited = true
		return Ticket{}, ErrBusy
	}
	for i := range l.work[path] {
		p := &l.work[path][i]
		if p.id != 0 {
			continue
		}
		f.seq++
		*p = pending{id: f.seq, bytes: n, start: at}
		l.used += n
		return Ticket{f, epoch, f.seq, d, path, i}, nil
	}
	// A busy account alone is not evidence that the aggregate limit binds.
	return Ticket{}, ErrBusy
}

// Finish settles scheduler work exactly once. Measured requires verified
// unique delivery. Timeout and Ambiguous are terminal local outcomes only;
// they never release mailbox charges or authorize a retransmission.
func (f *Flight) Finish(t Ticket, at time.Duration, result estimate.Outcome) error {
	if t.owner != f || t.epoch != f.epoch || t.id == 0 {
		return ErrTicket
	}
	l := &f.lanes[t.dir]
	p := &l.work[t.path][t.index]
	if p.id != t.id {
		return ErrTicket
	}
	if at < f.last || result > estimate.Timeout || (result == estimate.Measured && at <= p.start) {
		return ErrInput
	}
	s := &l.sample
	switch result {
	case estimate.Measured:
		if s.VerifiedBytes > ^uint64(0)-p.bytes {
			return ErrInput
		}
		s.VerifiedBytes += p.bytes
		s.Verified++
		// A slow but still on-time observation can veto growth, never
		// trigger a cut by itself. Keep Late tied to the actual target.
		if at-p.start > f.cfg.Target*9/10 {
			s.NearLimit = true
			s.NearCount++
		}
		if at-p.start > f.cfg.Target {
			s.Late++
		}
	case estimate.Timeout:
		s.Timeouts++
	case estimate.Ambiguous:
		s.Ambiguous++
	}
	if !p.signalled && (result != estimate.Measured || at-p.start > f.cfg.Target) {
		s.NewPressure++
	}
	l.used -= p.bytes
	*p = pending{}
	f.last = at
	return nil
}

type Reason uint8

const (
	Hold Reason = iota
	Protect
	Recover
	Gap
)

// Sample covers events since the previous tick. An overdue operation is
// counted once as new pressure, even if it stays outstanding across ticks.
type Sample struct {
	VerifiedBytes, Verified, Late, Timeouts, Ambiguous, NewPressure uint64
	Overdue                                                         int
	NearCount                                                       uint64
	Limited, NearLimit                                              bool
}
type Decision struct {
	Sample
	InFlight, Limit uint64
	Reason          Reason
}
type Plan struct {
	Epoch, Revision uint64
	At, Span        time.Duration
	Directions      [2]Decision
}

// Tick applies both budgets together. Shrinking never cancels admitted work.
// The result is a detached record of the decision, not an instruction to
// reconnect sockets. No tick or measurement is generated by the controller.
func (f *Flight) Tick(epoch uint64, now time.Duration) (Plan, error) {
	if epoch != f.epoch {
		return Plan{}, ErrEpoch
	}
	if now < f.last || now-f.tick < MinTick || f.revision == ^uint64(0) {
		return Plan{}, ErrInput
	}
	f.revision++
	plan := Plan{Epoch: epoch, Revision: f.revision, At: now, Span: now - f.tick}
	for i := range f.lanes {
		l := &f.lanes[i]
		s := l.sample
		for path := 0; path < f.cfg.Accounts; path++ {
			for j := range l.work[path] {
				p := &l.work[path][j]
				if p.id != 0 && now-p.start > f.cfg.Target {
					s.Overdue++
					if !p.signalled {
						s.NewPressure++
						p.signalled = true
					}
				}
			}
		}
		reason := l.decide(s, plan.Span, f.cfg)
		plan.Directions[i] = Decision{s, l.used, l.limit, reason}
		l.sample = Sample{}
	}
	f.last = now
	f.tick = now
	return plan, nil
}

func (l *lane) decide(s Sample, span time.Duration, cfg Config) Reason {
	if span > MaxTick {
		l.previousSlow = false
		l.nearTicks = 0
		l.healthy = 0
		return Gap
	}
	// Ignore sparse outliers on busy links. A lone late operation can
	// corroborate another tick but cannot trigger backoff by itself.
	slow := s.NewPressure > 0 && s.NewPressure >= (s.Verified+3)/4
	cut := slow && (s.NewPressure >= 2 || l.previousSlow)
	l.previousSlow = slow
	// Do not freeze healthy paths behind old, already signalled work.
	// Require two fresh on-time deliveries per overdue request and
	// tolerate at most one overdue request per two granted accounts.
	onTime := s.Verified - s.Late
	if s.NearLimit || s.NewPressure != 0 || s.Timeouts != 0 || s.Ambiguous != 0 || s.Overdue > cfg.Accounts/2 || onTime < uint64(s.Overdue)*2 || !s.Limited || onTime == 0 {
		l.healthy = 0
	} else if l.healthy < 4 {
		// Require two busy clean windows or four sparsely sampled ones.
		l.healthy++
		if onTime >= 4 {
			l.healthy++
		}
	}
	// Reduce exposure before a rate drop when at least three quarters
	// of a busy window have used 90% of the latency target, twice in
	// succession. A single spike only vetoes growth. This gentler cut
	// preserves 2.5 units per account, shared across the direction.
	next := l.limit
	floor := uint64(cfg.Accounts) * cfg.Unit * 5 / 2
	if s.Verified >= 4 && s.NearCount >= s.Verified-s.Verified/4 && l.limit > floor {
		l.nearTicks++
		if l.nearTicks == 2 {
			next = max(l.limit*3/4, floor)
			l.nearTicks = 0
		}
	} else {
		l.nearTicks = 0
	}
	if cut && l.limit > cfg.Unit {
		// Under pressure, reserve 20% of the target time for variation.
		// Recent service bounds the cut. It does not imply spare capacity.
		drain := uint64(min(float64(l.limit), float64(s.VerifiedBytes)*float64(cfg.Target)*0.8/float64(span)))
		// One unit of rounding slack keeps whole messages schedulable.
		// On small units allow progress around individual delayed replies.
		// Bound this reserve to 64 KiB regardless of account count.
		reserve := min(uint64(min(4, cfg.Accounts))*cfg.Unit, 64<<10)
		next = min(next, max(l.limit/2, drain+cfg.Unit, reserve))
	}
	if next < l.limit {
		l.limit = next
		l.previousSlow = false
		return Protect
	}
	if l.healthy >= 4 && l.limit < cfg.Ceiling {
		l.healthy = 0
		l.limit = min(cfg.Ceiling, l.limit+max(cfg.Unit, l.limit/2))
		return Recover
	}
	return Hold
}
