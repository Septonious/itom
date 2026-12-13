package mailstream

import (
	"time"
)

// Rank interactive work on the measured independent writer service, never on
// DNS receipt RTT or the bulk sender's rate estimate. Keep round-robin
// exploration and the existing actual admission checks in sendClassMode.
func (l *IMAPLink) rc35InteractiveOrder(start int, turn uint64, allowed [20]bool, excluded *mailAccountState, ranked *[20]int) []int {
	if bulk := l.recentFeedbackBulk(); bulk == 0 || time.Since(time.Unix(0, bulk)) >= time.Second {
		return l.idleInteractiveOrder(start, turn, allowed, excluded, ranked)
	}
	// Even an exploration turn must avoid a stalled serialized writer.
	// Preserve round-robin exploration for fast service and unmeasured links.
	explore := turn%5 == 0
	if explore && !l.adaptiveAccounts.Load() {
		return nil
	}
	now := time.Now()
	var storage [20]interactiveRoute
	routes := storage[:0]
	measured, slow := 0, 0
	for n := range l.accounts {
		i := (start + n) % len(l.accounts)
		a := l.accounts[i]
		cost := 24 * time.Hour
		if allowed[i] && a != excluded && a.mu.TryLock() {
			p := a.controlWriter
			if a.ready && !a.failed && !a.writerRecovering && p != nil && !a.parking.Load() && !a.scaleBlocked.Load() {
				// Unknown paths retain an exploration opportunity without being
				// preferred merely because they have no recorded service samples.
				service := 80 * time.Millisecond
				at, mean := a.controlServiceAt.Load(), a.controlServiceMean.Load()
				if mean > 0 && at > 0 && !now.Before(time.Unix(0, at)) && now.Sub(time.Unix(0, at)) <= 15*time.Second {
					service = time.Duration(mean + a.controlServiceJitter.Load())
					measured++
					if time.Duration(mean) >= 60*time.Millisecond {
						slow++
					}
				}
				service = max(service, 5*time.Millisecond)
				cost = service + time.Duration(len(a.interactive)+p.rc35WriterUsed())*max(10*time.Millisecond, service/2)
				// Feedback owns a reserved opportunity. Do not repeatedly choose a
				// writer with queued feedback over another equally ready path.
				if a.link != nil && a.link.adaptiveAccounts.Load() && service >= 60*time.Millisecond && p.rc35WriterUsed() == 1 && len(p.interactiveTags) == 1 {
					cost = nextControlCost(now, service, p.controlStarted.Load(), len(a.interactive))
				} else if len(a.feedbackQueue) > 0 {
					cost += max(5*time.Millisecond, service/4)
				}
			}
			a.mu.Unlock()
		}
		routes = append(routes, interactiveRoute{i, cost})
	}
	if measured < 2 || explore && slow*2 < measured {
		return nil
	}
	return rankInteractive(routes, 10*time.Millisecond, ranked)
}

// For serialized providers, a slot near its tagged reply is worth more
// than a fresh slot. Queued records coalesce on the next turn. Penalize
// exhausted batches and overdue replies instead of chasing stale writers.
func nextControlCost(now time.Time, service time.Duration, start int64, queued int) time.Duration {
	elapsed := now.Sub(time.Unix(0, start))
	if start <= 0 || elapsed < 0 || elapsed > service*3/2 {
		return 3 * service
	}
	return service + max(service/10, service-elapsed) + time.Duration(queued/12)*service
}
