package conductor

import (
	"time"

	"itom.local/engine/estimate"
)

// TargetReason explains the requested count. A profile grant can still be
// smaller and a new owner is not usable until it is verified.
type TargetReason uint8

const (
	TargetHold TargetReason = iota
	TargetInsufficient
	TargetPending
	TargetReduce
	TargetRestore
	TargetExpand
	TargetIdle
)

// DemandControl is an optional policy for a single device's variable
// grant experiments. It cannot change a Flight, open a socket or allocate
// an account. Fixed-grant qualification does not use it.
type DemandControl struct {
	generation, revision               uint64
	last                               time.Duration
	minimum, baseline, maximum, target int
	bad, busy                          [2]int
	pending                            [2]uint64
	clean                              int
	quiet                              time.Duration
}

func NewDemandControl(gen uint64, minimum, accounts int) (DemandControl, error) {
	base := (accounts + 1) / 2
	if gen == 0 || accounts < 1 || accounts > maxAccounts || minimum < 1 || minimum > base {
		return DemandControl{}, ErrInput
	}
	return DemandControl{generation: gen, minimum: minimum, baseline: base, maximum: accounts, target: base}, nil
}

func (c DemandControl) Target() int { return c.target }

func (c *DemandControl) reset() {
	c.bad, c.busy = [2]int{}, [2]int{}
	c.clean, c.quiet = 0, 0
	c.pending = [2]uint64{}
}

type demandEvidence struct {
	bad, busy, quiet, clean, progress bool
}

// Require a dedicated device aggregate scope on the same local monotonic
// clock as Tick. Never sum saturated paths or use a previous busy window
// as a current observation. Old timing tails can veto growth but never
// cause a cut. Only distinct terminal events can support two bad ticks.
func accountEvidence(tick Plan, m estimate.NetworkModel, d estimate.Direction, usable int, restoring bool) (demandEvidence, bool) {
	v := tick.Directions[d]
	q := m.Capacity.Paths[0][d]
	w := q.Observed
	if q.QueueState != estimate.Fresh || q.QueueAge != 0 || w.State != estimate.Fresh || w.Age != 0 ||
		w.Start != tick.At-tick.Span || w.End != tick.At || w.UsefulBytes != v.VerifiedBytes ||
		q.InFlight != v.InFlight || q.Window != v.Limit || v.Limit == 0 || v.PressureAt <= 0 || v.PressureAt > 2*time.Minute ||
		v.Late > v.Verified || v.PressureLate > v.Late || (v.Verified == 0) != (v.VerifiedBytes == 0) ||
		v.Overdue < 0 || v.Reason >= Gap {
		return demandEvidence{}, false
	}
	// A late measurement and its earlier overdue signal describe the
	// same operation. Do not use both as independent failure evidence.
	failed := v.Timeouts != 0 || v.Ambiguous != 0
	bad := failed || (v.PressureLate > 0 && v.PressureLate > (v.Verified-1)/4)
	idle := !w.Busy && q.Pending == 0 && q.InFlight == 0 && w.UsefulBytes == 0 && !failed && v.Overdue == 0 && v.NewPressure == 0
	if idle {
		return demandEvidence{quiet: true, clean: true}, true
	}
	s := m.Timing.Paths[0].Measurements[d][estimate.VerifiedDelivery][estimate.Loaded]
	recent := s.State == estimate.Fresh && s.Count > 0 && s.Age >= 0 && s.Age < tick.Span &&
		s.Min > 0 && s.Min <= s.Median && s.Median <= s.P95 && s.P95 <= s.P99 && s.P99 <= s.Max
	// Writer saturation requires both a denied admission and pending
	// work exceeding 1/16 of the verified bytes in the same interval.
	saturated := usable > 0 && v.BlockedWriters == usable && w.Busy && v.Verified >= 2 && q.Pending > w.UsefulBytes/16
	if restoring {
		// A few completions across a wide grant are too little evidence
		// for accelerated recovery. Require one per writer on average.
		saturated = saturated && v.Verified >= uint64(usable)
	}
	// Below baseline a few target misses can coexist with clear writer
	// pressure after the link recovers. Require on-time progress too.
	// Never extend this exception to growth above the baseline.
	timely := v.Late == 0 || (restoring && saturated && v.Late < v.Verified && v.PressureLate == 0)
	clean := recent && timely && v.Verified > 0 && !failed && s.Ambiguous == 0 && s.Timeouts == 0 &&
		v.Overdue == 0 && !v.NearLimit && v.NewPressure == 0 && v.Reason != Protect &&
		s.P95 <= v.PressureAt*9/10
	busy := clean && saturated
	return demandEvidence{bad: bad, clean: clean, busy: busy, progress: v.Verified > 0}, true
}

// Next is a value transition. Retain its result only with the matching
// profile decision. A retry after a stale profile revision must start
// from the unmodified control, using current usable capacity. Both
// directions need aligned full windows, including explicit idle samples.
func (c DemandControl) Next(tick Plan, m estimate.NetworkModel, usable int) (DemandControl, TargetReason, error) {
	if c.generation == 0 || tick.Epoch != c.generation || m.Generation != c.generation ||
		m.Timing.Generation != c.generation || m.Capacity.Generation != c.generation {
		return c, TargetHold, ErrEpoch
	}
	if tick.Revision <= c.revision || tick.Span < MinTick || tick.At < tick.Span || tick.At <= c.last ||
		m.At != tick.At || len(m.Timing.Paths) != 1 || len(m.Capacity.Paths) != 1 || usable < 0 || usable > c.maximum {
		return c, TargetHold, ErrInput
	}
	gap := tick.Span > MaxTick || tick.Revision != c.revision+1 || tick.At-tick.Span != c.last
	c.revision, c.last = tick.Revision, tick.At
	if gap {
		c.reset()
		return c, TargetInsufficient, nil
	}
	clean, progress, quiet := true, false, true
	for d := estimate.Upload; d <= estimate.Download; d++ {
		e, ok := accountEvidence(tick, m, d, usable, c.target < c.baseline)
		if !ok {
			c.reset()
			return c, TargetInsufficient, nil
		}
		clean = clean && e.clean
		progress = progress || e.progress
		quiet = quiet && e.quiet
		if e.bad {
			c.bad[d]++
		} else {
			c.bad[d] = 0
		}
		if e.busy {
			current := m.Capacity.Paths[0][d].Pending
			// After initial expansion, let a shrinking backlog drain
			// before spending another group of account leases.
			if c.target > c.baseline && current < c.pending[d] {
				c.busy[d] = 0
			}
			c.pending[d] = current
			c.busy[d] = min(c.busy[d]+1, 2)
		} else {
			c.busy[d] = 0
		}
	}
	if max(c.bad[0], c.bad[1]) >= 2 {
		c.reset()
		if usable > 0 && c.target > c.minimum {
			c.target = max(c.minimum, min(c.target, usable)-max(1, usable/4))
			return c, TargetReduce, nil
		}
		return c, TargetHold, nil
	}
	if quiet {
		c.clean = 0
		c.quiet = min(c.quiet+tick.Span, 4*time.Second)
		if c.quiet >= 4*time.Second && c.target > c.baseline {
			c.target = max(c.baseline, c.target-max(1, c.target/4))
			c.reset()
			return c, TargetIdle, nil
		}
		return c, TargetHold, nil
	}
	if usable != c.target {
		c.busy = [2]int{}
		c.quiet, c.clean = 0, 0
		return c, TargetPending, nil
	}
	c.quiet = 0
	if !clean || !progress {
		c.clean = 0
		c.busy = [2]int{}
		return c, TargetHold, nil
	}
	// Keep ordinary recovery strict. Mixed deadline results can only
	// qualify through two consecutive saturated ticks on the same side.
	if tick.Directions[0].Late == 0 && tick.Directions[1].Late == 0 {
		c.clean = min(c.clean+1, 4)
	} else {
		c.clean = 0
	}
	saturated := max(c.busy[0], c.busy[1]) >= 2
	if c.target < c.baseline {
		if !saturated && c.clean < 4 {
			return c, TargetHold, nil
		}
		step := 1
		if saturated {
			// No more than double, and at most three additional grants
			// per settled plan. Pending verification blocks another step.
			step = min(c.target, 3)
		}
		c.target = min(c.baseline, c.target+step)
		c.reset()
		return c, TargetRestore, nil
	}
	if c.target < c.maximum && saturated {
		c.target = min(c.maximum, c.target+max(1, c.target/2))
		c.reset()
		return c, TargetExpand, nil
	}
	return c, TargetHold, nil
}
