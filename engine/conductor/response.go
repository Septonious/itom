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

func minimumInterval(target time.Duration) time.Duration {
	return max(time.Nanosecond, target*63/(100*pacingBatches))
}

// Two consecutive verified turnarounds within one batch of the startup
// budget leave little room for a service change. Temporarily remove overlap.
// A lone slow receipt can change the next interval but cannot arm the hold.
func (l *lane) recordPace(cfg Config, elapsed time.Duration) {
	edge := max(0, cfg.Target*4/5-minimumInterval(cfg.Target))
	if l.limit >= pacingBatches*cfg.Unit && min(l.paceRTT, elapsed) > edge {
		l.noOverlap = 4 * time.Second
	}
	l.paceRTT = elapsed
}

func (l *lane) agePace(span time.Duration) {
	if span > MaxTick {
		l.paceRTT = 0
		l.noOverlap = 0
		return
	}
	l.noOverlap = max(0, l.noOverlap-span)
}

// Spread the initial flight over 80% of target. For faster verified service
// overlap 5% of the turnaround, or 8% once credit has bound this tick.
// The byte cap still takes precedence over every pacing decision.
func (l *lane) pacingInterval(cfg Config) time.Duration {
	base := minimumInterval(cfg.Target)
	if l.threshold <= cfg.Target {
		if l.limit < pacingBatches*cfg.Unit {
			return base
		}
		span := cfg.Target * 4 / 5
		if l.paceRTT == 0 || l.paceRTT >= span {
			return max(base, span/pacingBatches)
		}
		span = l.paceRTT
		if l.noOverlap == 0 {
			fraction := 95
			if l.sample.Limited {
				fraction = 92
			}
			span = span * time.Duration(fraction) / 100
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
