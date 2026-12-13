package mailstream

import "time"

// A 6 ms empty FETCH can coexist with a 110 ms CONTROL APPEND. In that case
// rotating every 12 ms demands more than eight serial writers even before
// OPEN, small DATA and maintenance. Allocate roughly half the publication
// opportunities to feedback, capped at 32 ms. No active probes or extra
// messages. Called under link.mu with this admission's exact grant mask.
func (l *IMAPLink) slowFeedbackInterval(allowed [20]bool, now time.Time) time.Duration {
	var sum time.Duration
	var eligible, samples, slow int
	for i, a := range l.accounts {
		if !allowed[i] || a.scaleBlocked.Load() {
			continue
		}
		eligible++
		at, mean := a.controlServiceAt.Load(), time.Duration(a.controlServiceMean.Load())
		if at <= 0 || mean <= 0 || !rc35Fresh(time.Unix(0, at), now, 3*time.Second) {
			continue
		}
		samples++
		sum += min(mean, 200*time.Millisecond)
		if mean >= 80*time.Millisecond {
			slow++
		}
	}
	if samples < 2 || slow*2 <= samples || samples*2 < eligible {
		return 0
	}
	return min(32*time.Millisecond, 2*sum/time.Duration(samples*eligible))
}

// Do not join the tail of a busy queue merely because all writers are in
// use. Prefer an unqueued writer with one free tag for the next burst. The
// publisher still reserves that tag for urgent work and waits for the other.
func (a *mailAccountState) feedbackNextLocked() bool {
	p := a.controlWriter
	return a.controlQueued == 0 && !a.reclaiming.Load() && p.actorControlActive.Load() == 0 &&
		len(a.feedbackQueue) == 0 && len(a.interactive) == 0 && len(p.interactiveTags) < cap(p.interactiveTags)
}
