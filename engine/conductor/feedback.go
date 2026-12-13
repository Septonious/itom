package conductor

import (
	"time"

	"itom.local/engine/estimate"
)

// Optional, scheduler-owned state. The plan is the actual most recent Tick
// on this flight. Neither its credit counters nor its identity come from a
// caller-supplied plan. A snapshot is reused only inside the decision turn.
type feedback struct {
	control          DemandControl
	observations     *estimate.Estimator
	snapshot         estimate.NetworkModel
	plan             Plan
	revision, grants uint64
}

// EnableDemand opts a newly attached flight into variable targets. The
// initial target must be half its authorized inventory, rounded up. Seed
// both counter directions at attach time and fold only this device's
// aggregate observations into the returned estimator. Do not reset it.
// A manual change of the device's demand disables this binding.
func (f *Flight) EnableDemand(minimum int, ttl time.Duration) (*estimate.Estimator, error) {
	b := f.binding
	if b == nil || b.profile.flights[b.device] != f {
		return nil, ErrRevision
	}
	d := b.profile.view.Demand[b.device]
	if d.Generation != f.epoch {
		return nil, ErrEpoch
	}
	if b.feedback != nil || f.revision != 0 || f.seq != 0 {
		return nil, ErrBusy
	}
	control, err := NewDemandControl(f.epoch, minimum, d.Allowed.Count())
	if err != nil || control.Target() != d.Target {
		return nil, ErrInput
	}
	m, err := estimate.NewEstimator(f.epoch, 1, ttl, MinTick, MaxTick)
	if err != nil {
		return nil, err
	}
	control.last = f.tick
	b.feedback = &feedback{control: control, observations: m}
	return m, nil
}

// ApplyDemand consumes one batch of device ticks from the same scheduler
// instant and profile revision. Fold counters after Tick, then apply before
// reserving, admitting more work or changing the profile. The scheduler
// chooses the due devices. Each device can contribute at most once per tick.
// No target, streak, or account assignment is published on an error.
// Fixed-grant devices do not participate. Reasons are indexed by device.
func (p *Profile) ApplyDemand(expected uint64, due ...*Flight) ([ProfileDevices]TargetReason, error) {
	var reasons [ProfileDevices]TargetReason
	if !p.current(expected) {
		return reasons, ErrRevision
	}
	if len(due) == 0 || len(due) > ProfileDevices {
		return reasons, ErrInput
	}
	var seen [ProfileDevices]bool
	vacancy := false
	for _, f := range due {
		if f == nil || f.binding == nil || f.binding.profile != p || p.flights[f.binding.device] != f {
			return reasons, ErrRevision
		}
		b := f.binding
		a := b.feedback
		if a == nil || a.revision != expected || f.epoch != p.view.Demand[b.device].Generation {
			return reasons, ErrRevision
		}
		if seen[b.device] || a.plan.Revision <= a.control.revision || f.last != f.tick || f.tick != due[0].tick {
			return reasons, ErrInput
		}
		// Two events may share the same clock value. Catch grants and
		// settlements after the snapshot even on a coarse clock.
		if f.seq != a.grants || f.lanes[0].used != a.plan.Directions[0].InFlight ||
			f.lanes[1].used != a.plan.Directions[1].InFlight {
			return reasons, ErrInput
		}
		// Failed immediately retires the owner but leaves the last plan
		// intact. Reconcile a vacancy once even if the target holds.
		// Failed slots stay excluded until an explicit owner retry.
		vacancy = vacancy || p.view.Plan.Granted(b.device)&p.view.Failed[b.device] != 0
		seen[b.device] = true
	}
	demand := p.view.Demand
	var next [ProfileDevices]DemandControl
	for _, f := range due {
		a, i := f.binding.feedback, f.binding.device
		if err := a.observations.ModelInto(f.tick, &a.snapshot); err != nil {
			return [ProfileDevices]TargetReason{}, err
		}
		c, reason, err := a.control.Next(a.plan, a.snapshot, p.view.Usable[i].Count())
		if err != nil {
			return [ProfileDevices]TargetReason{}, err
		}
		next[i], reasons[i], demand[i].Target = c, reason, c.Target()
	}
	if vacancy || demand != p.view.Demand {
		if err := p.reconcile(expected, demand, Assignments{}, true); err != nil {
			return [ProfileDevices]TargetReason{}, err
		}
	}
	for _, f := range due {
		f.binding.feedback.control = next[f.binding.device]
	}
	return reasons, nil
}
