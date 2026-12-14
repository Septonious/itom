package mailstream

import "time"

// One counter per control reader, owned by receiveControl. Pace empty
// completions, never a successful page. Charge command wall time once.
// A slow service already limits the request rate without extra sleeping.
type readerCadence struct {
	empty      int
	lastReport time.Time
	lastPage   time.Time
}

type mailReadObserver interface {
	ObserveMailRead(string, time.Time, time.Duration)
}

// Report only the local reader's measured command time. No additional queries.
func (r *readerCadence) report(p *mailPipe, now time.Time) {
	if p.observer == nil || now.Sub(r.lastReport) < time.Second {
		return
	}
	r.lastReport = now
	p.observer.ObserveMailRead(p.path.Peer, now, time.Duration(p.latency.Load()))
}

func (r *readerCadence) progress(now time.Time) {
	r.empty = 0
	r.lastPage = now
}

func (r *readerCadence) afterEmpty(start time.Time, command, floor time.Duration) time.Duration {
	// Preserve RC22's short active loop for the start of a burst. Only
	// sustained empty reads pay the full quiet-period delay.
	r.empty = min(r.empty+1, 16)
	switch {
	case r.empty <= 3:
		return floor
	case r.empty <= 8:
		return max(floor, 8*time.Millisecond-command)
	case r.empty < 16:
		return max(floor, 12*time.Millisecond-command)
	default:
		// Cap the extra wait only on a reader that delivered a page in
		// the preceding second. Empty calls cannot renew the shorter period.
		period := 20 * time.Millisecond
		if age := start.Sub(r.lastPage); !r.lastPage.IsZero() && age >= 0 && age < time.Second {
			period = 13 * time.Millisecond
		}
		return max(floor, period-command)
	}
}

// A shared coalescing deadline must not be decided by the first few
// configured accounts. Vote on the existing delay bands in a single pass.
// The lower median preserves responsive half-pools during asymmetric stalls.
func (l *IMAPLink) feedbackServiceDelay(now int64) time.Duration {
	var fast, medium, count int
	for _, a := range l.accounts {
		if a.unallocated.Load() || a.scaleBlocked.Load() || a.parking.Load() || !a.mu.TryLock() {
			continue
		}
		p := a.control
		ignore := a.failed
		a.mu.Unlock()
		if p == nil || ignore {
			continue
		}
		at, d := p.latencyAt.Load(), time.Duration(p.latency.Load())
		if at <= 0 || now < at || now-at > int64(3*time.Second) || d <= 0 {
			continue
		}
		count++
		if d < 40*time.Millisecond {
			fast++
		} else if d < 60*time.Millisecond {
			medium++
		}
	}
	if count != 0 && fast*2 >= count {
		return 12 * time.Millisecond
	}
	if (fast+medium)*2 < count {
		return 24 * time.Millisecond
	}
	return 16 * time.Millisecond
}
