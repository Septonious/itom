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
