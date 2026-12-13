// Package conductor owns local admission policy. Only the scheduler calls it.
// It never performs I/O, grants accounts or changes application credit.
package conductor

import (
	"errors"
	"math"
	"math/bits"
	"time"

	"itom.local/engine/estimate"
)

const (
	maxAccounts        = 20
	slots              = 16 // one bit per pending ticket, per account and direction
	fullSlots   uint16 = (1 << slots) - 1
	MinTick            = 250 * time.Millisecond
	MaxTick            = time.Second
)

var (
	ErrInput  = errors.New("invalid flight observation or clock")
	ErrEpoch  = errors.New("wrong flight generation")
	ErrBusy   = errors.New("flight budget exhausted")
	ErrTicket = errors.New("unknown or settled flight ticket")
)

// Config is fixed for a scheduler epoch. Accounts counts granted paths
// on fixed flights and stable inventory slots on profile-bound flights.
// Indices start at zero. Limits refer to useful bytes per direction.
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
type admissionMode uint8

const (
	unset admissionMode = iota
	immediate
	paced
)

type lane struct {
	partialUnit  bool  // sub-unit command in this outstanding flight
	earlyGrants  uint8 // consecutive grants ahead of the rotating stream
	nextHead     uint8 // next independent application head after a grant
	floor        responseFloor
	threshold    time.Duration
	pressureLate uint64
	mode         admissionMode
	blocked      bool          // a request waited on pacing, credit or a path slot
	gapSeen      bool          // one short unblocked gap in this tick
	burst        time.Duration // remaining time at minimum spacing
	refill       time.Duration
	paceRTT      time.Duration // latest verified service in this nonempty flight
	noOverlap    time.Duration // remaining conservative pacing time
	sent         uint64
	occupied     [maxAccounts]uint16
	work         [maxAccounts][slots]pending
	used, limit  uint64
	sample       Sample
	previousSlow bool
	nearTicks    int
	healthy      int
}
type Flight struct {
	binding              *deviceBinding
	writers              *writerTable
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

// NewResponsiveFlight uses recent verified service to distinguish sustained
// delay from a growing queue. The original target remains the reporting gate.
func NewResponsiveFlight(epoch uint64, at time.Duration, cfg Config) (*Flight, error) {
	f, err := NewFlight(epoch, at, cfg)
	if err != nil {
		return nil, err
	}
	for i := range f.lanes {
		f.lanes[i].threshold = cfg.Target
	}
	return f, nil
}

// Begin reserves space before dispatch. ErrBusy leaves work with its caller.
// Retry only when a completion or a policy change can free space. All times
// are scheduler offsets on one monotonic clock, including callback processing.
func (f *Flight) Begin(epoch uint64, d estimate.Direction, path int, n uint64, at time.Duration) (Ticket, error) {
	if f.writers != nil {
		return Ticket{}, ErrWriter
	}
	ticket, _, err := f.admit(epoch, d, path, n, at, immediate)
	return ticket, err
}

// BeginPaced returns an absolute monotonic retry offset on a pacing hold.
// ErrBusy with zero offset requires completion or a policy change instead.
// The caller owns the timer. The first grant fixes the admission mode for
// that direction until rebind, preventing unpaced calls bypassing the budget.
func (f *Flight) BeginPaced(epoch uint64, d estimate.Direction, path int, n uint64, at time.Duration) (Ticket, time.Duration, error) {
	if f.writers != nil {
		return Ticket{}, 0, ErrWriter
	}
	return f.admit(epoch, d, path, n, at, paced)
}

func (f *Flight) admit(epoch uint64, d estimate.Direction, path int, n uint64, at time.Duration, mode admissionMode) (Ticket, time.Duration, error) {
	if epoch != f.epoch {
		return Ticket{}, 0, ErrEpoch
	}
	if d > estimate.Download || path < 0 || path >= f.cfg.Accounts || n == 0 || n > f.cfg.Unit || at < f.last || f.seq == ^uint64(0) {
		return Ticket{}, 0, ErrInput
	}
	l := &f.lanes[d]
	if l.mode != unset && l.mode != mode {
		return Ticket{}, 0, ErrInput
	}
	var interval time.Duration
	if mode == paced {
		interval = f.refillInterval(l, n)
		if at > math.MaxInt64-interval {
			return Ticket{}, 0, ErrInput
		}
	}
	f.last = at
	if l.used >= l.limit || n > l.limit-l.used {
		l.sample.Limited = true
		l.blocked = true
		return Ticket{}, 0, ErrBusy
	}
	// Allow at least one unit even after a cut or on a small grant.
	// Time spent idle never accumulates additional batches.
	if mode == paced && at < l.refill && n > l.batchRoom(f.cfg.Unit) {
		// With an elevated floor, spacing can bind before the byte cap.
		// Record demand only. Recovery still needs verified progress.
		if l.threshold > f.cfg.Target {
			l.sample.Limited = true
		}
		l.blocked = true
		return Ticket{}, l.refill, ErrBusy
	}
	// Preserve the lowest free index used by the original linear search.
	if free := fullSlots &^ l.occupied[path]; free != 0 {
		i := bits.TrailingZeros16(free)
		p := &l.work[path][i]
		l.mode = mode
		if mode == paced {
			if at >= l.refill {
				l.observeGap(f.cfg, at-l.refill, interval)
				l.blocked = false
				l.sent = 0
				// Keep the cadence through small scheduler delays. Reset after
				// a larger slip so a stalled owner cannot bank a burst.
				if l.refill != 0 && at-l.refill <= interval/4 {
					l.refill += interval
				} else {
					l.refill = at + interval
				}
			}
			l.partialUnit = l.partialUnit || n < f.cfg.Unit
			l.sent += n
		}
		f.seq++
		*p = pending{id: f.seq, bytes: n, start: at}
		l.occupied[path] |= 1 << i
		l.used += n
		return Ticket{f, epoch, f.seq, d, path, i}, 0, nil
	}
	l.blocked = true
	// A busy account alone is not evidence that the aggregate limit binds.
	return Ticket{}, 0, ErrBusy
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
	threshold := max(l.threshold, f.cfg.Target)
	switch result {
	case estimate.Measured:
		if s.VerifiedBytes > ^uint64(0)-p.bytes {
			return ErrInput
		}
		s.VerifiedBytes += p.bytes
		s.Verified++
		if l.mode == paced {
			l.recordPace(f.cfg, at-p.start)
		}
		if at-p.start > f.cfg.Target {
			s.Late++
		}
		if l.threshold != 0 {
			l.floor.record(at - p.start)
		}
		// Report misses against the configured target even when feedback
		// is evaluated against a different local pressure threshold.
		if at-p.start > threshold*9/10 {
			s.NearLimit = true
			s.NearCount++
		}
		if at-p.start > threshold {
			l.pressureLate++
		}
	case estimate.Timeout:
		s.Timeouts++
	case estimate.Ambiguous:
		s.Ambiguous++
	}
	if !p.signalled && (result != estimate.Measured || at-p.start > threshold) {
		s.NewPressure++
	}
	l.used -= p.bytes
	if l.used == 0 {
		l.paceRTT = 0
		l.noOverlap = 0
		l.burst = 0
		l.blocked, l.gapSeen, l.partialUnit = false, false, false
	}
	l.occupied[t.path] &^= 1 << t.index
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
// Late always uses Config.Target. NearCount, NearLimit, NewPressure and
// Overdue describe the control threshold reported in Decision.PressureAt.
// Limited includes demand held by pacing on an elevated responsive lane.
type Sample struct {
	VerifiedBytes, Verified, Late, Timeouts, Ambiguous, NewPressure uint64
	Overdue                                                         int
	NearCount                                                       uint64
	Limited, NearLimit                                              bool
}
type Decision struct {
	// Maximum busy writers on failed device admissions this tick.
	// Byte and pacing holds alone do not imply writer saturation.
	BlockedWriters int
	Sample
	InFlight, Limit uint64
	PressureAt      time.Duration
	PressureLate    uint64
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
	var ready [2]int
	plan := Plan{Epoch: epoch, Revision: f.revision, At: now, Span: now - f.tick}
	for i := range f.lanes {
		l := &f.lanes[i]
		s := l.sample
		threshold := max(l.threshold, f.cfg.Target)
		for path := 0; path < f.cfg.Accounts; path++ {
			for mask := l.occupied[path]; mask != 0; mask &= mask - 1 {
				p := &l.work[path][bits.TrailingZeros16(mask)]
				if now-p.start > threshold {
					s.Overdue++
					if !p.signalled {
						s.NewPressure++
						p.signalled = true
					}
				}
			}
		}
		cfg := f.cfg
		if f.binding != nil {
			// Stable path IDs span the inventory, but per-path pressure
			// allowances belong only to usable writers in this direction.
			// Retain all outstanding debt, including retiring paths above.
			active := 0
			for _, w := range f.writers[i] {
				if w != nil && w.ready {
					active++
				}
			}
			ready[i] = active
			cfg.Accounts = max(1, active)
		}
		pressure := s
		pressure.Late = l.pressureLate
		reason := l.decide(pressure, plan.Span, cfg)
		if l.threshold != 0 {
			l.threshold = l.floor.next(plan.Span, f.cfg.Target)
		}
		plan.Directions[i] = Decision{
			Sample: s, InFlight: l.used, Limit: l.limit, Reason: reason,
			PressureAt: threshold, PressureLate: l.pressureLate,
		}
		if f.binding != nil {
			plan.Directions[i].BlockedWriters = f.binding.blocked[i]
			f.binding.blocked[i] = 0
		}
		l.pressureLate = 0
		l.sample = Sample{}
		l.agePace(plan.Span)
		l.ageBurst(s, plan.Span)
	}
	f.last = now
	f.tick = now
	if f.binding != nil && f.binding.feedback != nil {
		a := f.binding.feedback
		a.plan, a.revision, a.grants = plan, f.binding.profile.Revision(), f.seq
	}
	if f.binding != nil && f.binding.history != nil {
		f.binding.record(plan, f.cfg.Target, ready)
	}
	return plan, nil
}

func (l *lane) decide(s Sample, span time.Duration, cfg Config) Reason {
	if span > MaxTick {
		l.previousSlow = false
		l.nearTicks = 0
		l.healthy = 0
		return Gap
	}
	// Keep the configured target for reporting. Only the decision uses
	// the recent service floor, and only on an opted-in lane.
	moderate := l.threshold > cfg.Target && l.threshold <= cfg.Target*3/2
	perOverdue, busy := uint64(2), uint64(4)
	if l.threshold != 0 {
		busy = 2
		if l.threshold > cfg.Target {
			perOverdue = 1
		}
		if l.threshold > cfg.Target*3/2 {
			// Keep at most 1.5 units per path, pooled by direction.
			cfg.Ceiling = min(cfg.Ceiling, 3*uint64(cfg.Accounts)*cfg.Unit/2)
		}
		cfg.Target = l.threshold
	}
	// Ignore sparse outliers on busy links. A lone late operation can
	// corroborate another tick but cannot trigger backoff by itself.
	slow := s.NewPressure > 0 && s.NewPressure >= (s.Verified+3)/4
	cut := slow && (s.NewPressure >= 2 || l.previousSlow)
	l.previousSlow = slow
	// Do not freeze healthy paths behind old, already signalled work.
	// Even on a slow path require repeated verified progress and tolerate
	// at most one old request per two grants. All remain fully charged.
	onTime := s.Verified - s.Late
	if s.NearLimit || s.NewPressure != 0 || s.Timeouts != 0 || s.Ambiguous != 0 || s.Overdue > cfg.Accounts/2 || onTime < uint64(s.Overdue)*perOverdue || !s.Limited || onTime == 0 {
		l.healthy = 0
	} else if l.healthy < 4 {
		// Require two busy clean windows or four sparsely sampled ones.
		l.healthy++
		if onTime >= busy {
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
	next = min(next, cfg.Ceiling)
	if next < l.limit {
		l.healthy = 0
		l.limit = next
		l.previousSlow = false
		return Protect
	}
	if l.healthy >= 4 && l.limit < cfg.Ceiling {
		l.healthy = 0
		step := max(cfg.Unit, l.limit/2)
		if moderate {
			// Restore one additional window after corroborated clean
			// progress. The elevated pacing interval still limits bursts.
			step = l.limit
		}
		l.limit = min(cfg.Ceiling, l.limit+step)
		return Recover
	}
	return Hold
}
