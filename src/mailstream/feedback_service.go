package mailstream

import "time"

const maxSlowFeedback = 64 * time.Millisecond

// A 6 ms empty FETCH can coexist with a 110 ms CONTROL APPEND. In that case
// rotating every 12 ms demands more than eight serial writers even before
// OPEN, small DATA and maintenance. Allocate roughly half the publication
// opportunities to feedback, or a third for very slow service. No active probes or extra
// messages. Called under link.mu with this admission's exact grant mask.
func (l *IMAPLink) slowFeedbackInterval(allowed [20]bool, now time.Time) time.Duration {
	var sum time.Duration
	var eligible, samples, slow int
	// A 60–80 ms writer pool under DATA load also needs a shared
	// deadline. With eight 68 ms writers and a 40 Hz foreground stream,
	// 83 independent feedback turns/s would exceed 8 / .068 = 118/s.
	threshold := 80 * time.Millisecond
	if last := l.recentFeedbackBulk(); last > 0 && rc35Fresh(time.Unix(0, last), now, 300*time.Millisecond) {
		threshold = 60 * time.Millisecond
	}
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
		if mean >= threshold {
			slow++
		}
	}
	if samples < 2 || slow*2 <= samples || samples*2 < eligible {
		return 0
	}
	// At 160 ms with eight serialized publishers, rotating feedback
	// every 32 ms consumes 31 of 50 turns/s. Leave room for short
	// records, especially when several publishers have long tails.
	if sum >= time.Duration(samples)*125*time.Millisecond {
		return min(maxSlowFeedback, 3*sum/time.Duration(samples*eligible))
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

// A small record every 25 or 50 ms used to look like a succession of
// isolated events. At 100 ms per publication, two copies of a 40 Hz train
// can occupy all eight writers by themselves. Suppress only the optional
// copy for traffic inside a recently measured service round.
func (a *mailAccountState) hedgeAfter(now time.Time) time.Duration {
	const normal = 20 * time.Millisecond
	if a.link == nil || !a.link.adaptiveAccounts.Load() {
		return normal
	}
	at, mean := a.controlServiceAt.Load(), time.Duration(a.controlServiceMean.Load())
	if at <= 0 || mean < 60*time.Millisecond || !rc35Fresh(time.Unix(0, at), now, 3*time.Second) {
		return normal
	}
	return min(125*time.Millisecond, mean)
}

// A primary may preempt a feedback wait on an otherwise empty writer.
// Never prefer it to a free writer when it is already processing a command.
func (a *mailAccountState) readyToJoinLocked() bool {
	p := a.controlWriter
	return a.controlQueued > 0 && len(a.interactive) == 0 && len(a.fast) == 0 && p.actorControlActive.Load() == 0 &&
		len(p.interactiveTags) == 0 && !a.reclaiming.Load()
}
