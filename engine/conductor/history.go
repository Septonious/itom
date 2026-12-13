package conductor

import "time"

// DecisionHistory is the maximum number of retained ticks per enabled
// device. At MinTick this covers 32 seconds. There is no separate timer.
const DecisionHistory = 128

// TickSummary describes the profile as it was when the flight made its
// credit decision, before the owner applies any subsequent target change.
// Times are local scheduler offsets. Retain counts, never identity masks,
// operation identifiers, payloads or references to mutable state.
type TickSummary struct {
	At, Span, Target                                       time.Duration
	Requested, Granted, Starting, Usable, Draining, Failed int
	Ready                                                  [2]int
	Directions                                             [2]Decision
}

type decisionLog struct {
	ticks [DecisionHistory]TickSummary
	total uint64
}

func (b *deviceBinding) clearHistory() {
	if b.history != nil {
		clear(b.history.ticks[:])
		b.history = nil
	}
}

// TraceDecisions enables or disables bounded history for this profile
// flight. Only the scheduler calls it. Repeated enable preserves history.
// Disable, rebind and detach discard it. Counters remain active either way.
func (f *Flight) TraceDecisions(enabled bool) error {
	b := f.binding
	if b == nil {
		return ErrInput
	}
	if !enabled {
		b.clearHistory()
		return nil
	}
	if b.profile.flights[b.device] != f || b.profile.view.Demand[b.device].Generation != f.epoch {
		return ErrEpoch
	}
	if b.history == nil {
		b.history = new(decisionLog)
	}
	return nil
}

func (b *deviceBinding) record(plan Plan, target time.Duration, ready [2]int) {
	v, i := &b.profile.view, b.device
	h := b.history
	h.ticks[h.total%DecisionHistory] = TickSummary{
		At: plan.At, Span: plan.Span, Target: target,
		Requested: v.Demand[i].Target, Granted: v.Plan.Granted(i).Count(),
		Starting: v.Starting[i].Count(), Usable: v.Usable[i].Count(),
		Draining: v.Draining[i].Count(), Failed: v.Failed[i].Count(),
		Ready: ready, Directions: plan.Directions,
	}
	// Each record requires a new flight revision, which never wraps.
	h.total++
}

// RecentDecisions copies the newest ticks fitting dst in chronological
// order on the scheduler. Only dst[:n] is valid. Omitted includes both
// overwritten ticks and those excluded by the caller's buffer size.
func (f *Flight) RecentDecisions(dst []TickSummary) (n int, omitted uint64) {
	if f.binding == nil || f.binding.history == nil {
		return 0, 0
	}
	h := f.binding.history
	n = int(min(h.total, DecisionHistory, uint64(len(dst))))
	omitted = h.total - uint64(n)
	start := int(omitted % DecisionHistory)
	copied := copy(dst[:n], h.ticks[start:])
	copy(dst[copied:n], h.ticks[:n-copied])
	return n, omitted
}
