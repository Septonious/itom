package mailstream

import (
	"slices"
	"time"
)

type roundSample struct {
	at      time.Time
	elapsed time.Duration
}

// The session receive loop is the only publisher of verified pinned replies.
// Keep a fixed history, never a pointer chain or data across generations.
func (a *mailAccountState) recordRound(id SessionID, now time.Time, elapsed time.Duration) {
	r := &verifiedRound{id: id, at: now, elapsed: elapsed}
	if prev := a.round.Load(); prev != nil && prev.id == id && !now.Before(prev.at) {
		r.prior[0] = roundSample{prev.at, prev.elapsed}
		r.prior[1] = prev.prior[0]
	}
	a.round.Store(r)
}

// A quick tagged APPEND can still wait several reader turns at the other
// end. Compare authenticated same-account rounds against peers in this
// grant. Avoid treating a common route slowdown as an individual outlier.
// Three fresh replies displace a spike even before it ages out.
func (l *IMAPLink) delayedControlPaths(id SessionID, allowed [20]bool, now time.Time) (delayed [20]bool) {
	var latest, peaks [20]time.Duration
	n := 0
	for i, a := range l.accounts {
		if !allowed[i] || a.scaleBlocked.Load() {
			continue
		}
		r := a.round.Load()
		if r == nil || r.id != id || r.elapsed <= 0 || now.Before(r.at) || now.Sub(r.at) > 5*time.Second {
			continue
		}
		latest[n] = r.elapsed
		n++
		peaks[i] = r.elapsed
		for _, prev := range r.prior {
			if prev.elapsed > peaks[i] && now.Sub(prev.at) <= 6*time.Second {
				peaks[i] = prev.elapsed
			}
		}
	}
	if n < 5 {
		return
	}
	slices.Sort(latest[:n])
	middle := (latest[(n-1)/2] + latest[n/2]) / 2
	cutoff := max(250*time.Millisecond, middle+middle/2)
	preferred := n
	for i, peak := range peaks {
		if peak > cutoff {
			delayed[i] = true
			preferred--
		}
	}
	// Do not concentrate an entire grant on a single surviving writer.
	if preferred < 2 {
		return [20]bool{}
	}
	return
}
