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

// A late timer following ErrBusy is not a gap in demand. Require two
// short gaps beyond ordinary wakeup jitter and half a window of verified
// progress in this tick. Never carry unused bytes or time into a batch.
func (l *lane) observeGap(cfg Config, slip, interval time.Duration) {
	if l.blocked || l.paceRTT == 0 || slip <= interval/4 || slip >= cfg.Target/10 ||
		l.limit != cfg.Ceiling || l.limit < pacingBatches*cfg.Unit || l.threshold > cfg.Target {
		return
	}
	if l.gapSeen && l.sample.VerifiedBytes >= l.limit/2 && cleanService(l.sample) {
		l.burst = 2 * time.Second
	}
	l.gapSeen = true
}

func cleanService(s Sample) bool {
	return !s.NearLimit && s.Timeouts == 0 && s.Ambiguous == 0 && s.Overdue == 0 && s.Late == 0
}

func (l *lane) ageBurst(s Sample, span time.Duration) {
	l.gapSeen = false
	if span > MaxTick || !cleanService(s) || s.Verified == 0 {
		l.burst = 0
		return
	}
	l.burst = max(0, l.burst-span)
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
		// For intermittent demand, use the existing fastest cadence.
		// Keep the conservative overlap history for the return to saturation.
		if l.burst > 0 && l.limit == cfg.Ceiling && cleanService(l.sample) {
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

// Shorten only the next batch interval of an already qualified burst.
// Two whole units must fit per batch. Sub-unit work selects the normal
// cadence until the direction drains. With a profile, every charged role
// must belong to this device's usable grants, including during handoffs.
func (f *Flight) refillInterval(l *lane, n uint64) time.Duration {
	cfg := f.cfg
	interval := l.pacingInterval(cfg)
	if f.writers == nil || l.burst == 0 || l.partialUnit || n != cfg.Unit ||
		l.limit < 2*pacingBatches*cfg.Unit || l.paceRTT == 0 || l.limit != cfg.Ceiling ||
		l.threshold > cfg.Target || !cleanService(l.sample) {
		return interval
	}
	if b := f.binding; b != nil {
		v := &b.profile.view
		if v.Sockets != RolesPerAccount*v.Usable[b.device].Count() {
			return interval
		}
	}
	return max(time.Nanosecond, interval*3/4)
}
