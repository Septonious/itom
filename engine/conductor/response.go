package conductor

import "time"

// responseFloor retains one minimum per decision window. A single slow
// operation cannot shift the threshold. No extra probes or clocks are used.
type responseFloor struct {
	current time.Duration
	history [4]time.Duration
	cursor  int
}

func (r *responseFloor) record(d time.Duration) {
	if r.current == 0 || d < r.current {
		r.current = d
	}
}

// Empty windows age evidence out. Never carry a floor across a missed tick.
// A verified low-latency completion can restore the original target at once.
func (r *responseFloor) next(span, target time.Duration) time.Duration {
	if span > MaxTick {
		*r = responseFloor{}
		return target
	}
	r.history[r.cursor] = r.current
	r.cursor = (r.cursor + 1) % len(r.history)
	r.current = 0
	var value time.Duration
	count := 0
	for _, v := range r.history {
		if v == 0 {
			continue
		}
		count++
		if value == 0 || v < value {
			value = v
		}
	}
	if count < 2 || value < target*9/10 {
		return target
	}
	return min(target*2, value+target*2/5)
}

const pacingBatches = 32

// A full window sent before the first receipts creates a gap in which
// newly ready work waits for credit. Spread the first window over 80% of
// target. With verified service, leave 10% of the observed turnaround for
// overlap. Revert to startup spacing when the turnaround uses that budget.
// Keep the original minimum spacing and never bank unused time.
func (l *lane) pacingInterval(cfg Config) time.Duration {
	base := max(time.Nanosecond, cfg.Target*63/(100*pacingBatches))
	if l.threshold <= cfg.Target {
		// Below one whole unit per batch, interval scaling would slow
		// recovery on small windows. Keep their existing cadence.
		if l.limit < pacingBatches*cfg.Unit {
			return base
		}
		span := cfg.Target * 4 / 5
		if l.paceRTT > 0 && l.paceRTT < span {
			span = l.paceRTT * 9 / 10
		}
		return max(base, span/pacingBatches)
	}
	// Elevated service floors retain their own constrained pacing.
	batches := min(pacingBatches, l.limit/cfg.Unit)
	span := cfg.Target
	if l.threshold > cfg.Target*3/2 {
		span = l.threshold
	}
	// Retain the same 20% headroom as the service-based flight cut.
	return max(base, span*4/5/time.Duration(batches))
}
