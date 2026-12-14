package mailstream

import (
	"slices"
	"time"
)

// One orderer for small records and the first reservation in a receipt
// batch. Keep DATA striping, pinned challenges and admission separate.
// The local FETCH time never estimates the remote reader of an APPEND.
type publicationClass uint8

const (
	idleRecord publicationClass = iota
	loadedRecord
	receiptBurst
)

type verifiedRound struct {
	id      SessionID
	at      time.Time
	elapsed time.Duration
	prior   [2]roundSample
}

// Called under the account lock. A verified same-account round expires
// on generation change or after five seconds, whichever comes first.
func (a *mailAccountState) recentRound(now time.Time) time.Duration {
	r := a.round.Load()
	if r == nil || r.id != a.id || now.Before(r.at) || now.Sub(r.at) > 5*time.Second {
		return 0
	}
	return r.elapsed
}

func (a *mailAccountState) roundPenalty(now time.Time) time.Duration {
	return min(150*time.Millisecond, max(0, a.recentRound(now)-300*time.Millisecond)/2)
}

func (l *IMAPLink) idleInteractiveOrder(start int, turn uint64, allowed [20]bool, excluded *mailAccountState, ranked *[20]int) []int {
	now := time.Now()
	if last := l.recentFeedbackBulk(); last > 0 && now.Sub(time.Unix(0, last)) < time.Second {
		return nil
	}
	return l.publicationOrder(idleRecord, start, turn, allowed, excluded, ranked, now)
}

func (l *IMAPLink) rc35InteractiveOrder(start int, turn uint64, allowed [20]bool, excluded *mailAccountState, ranked *[20]int) []int {
	now := time.Now()
	if last := l.recentFeedbackBulk(); last == 0 || now.Sub(time.Unix(0, last)) >= time.Second {
		return l.idleInteractiveOrder(start, turn, allowed, excluded, ranked)
	}
	return l.publicationOrder(loadedRecord, start, turn, allowed, excluded, ranked, now)
}

func (l *IMAPLink) publicationOrder(class publicationClass, start int, turn uint64, allowed [20]bool, excluded *mailAccountState, ranked *[20]int, now time.Time) []int {
	if len(l.accounts) == 0 || class == idleRecord && turn%uint64(len(l.accounts)) == 0 {
		return nil
	}
	explore := class == loadedRecord && turn%5 == 0
	if explore && !l.adaptiveAccounts.Load() {
		return nil
	}
	var storage [20]interactiveRoute
	var rounds [20]time.Duration
	routes := storage[:len(l.accounts)]
	measured, slow := 0, 0
	var sum time.Duration
	for n := range routes {
		i := (start + n) % len(routes)
		a := l.accounts[i]
		routes[n] = interactiveRoute{i, 24 * time.Hour}
		if !allowed[i] || a == excluded || !a.mu.TryLock() {
			continue
		}
		p := a.controlWriter
		if a.ready && !a.failed && !a.writerRecovering && p != nil && !a.parking.Load() && !a.scaleBlocked.Load() {
			service := 80 * time.Millisecond
			age := now.Sub(time.Unix(0, a.controlServiceAt.Load()))
			ttl := 15 * time.Second
			if class == receiptBurst {
				ttl = 3 * time.Second
			}
			if mean := time.Duration(a.controlServiceMean.Load()); mean > 0 && age >= 0 && age <= ttl {
				service = max(5*time.Millisecond, mean+time.Duration(a.controlServiceJitter.Load()))
				measured++
				sum += min(200*time.Millisecond, service)
				if mean >= 60*time.Millisecond {
					slow++
				}
			}
			routes[n].cost = a.publicationCost(class, p, now, service)
			if class == receiptBurst {
				routes[n].cost += a.roundPenalty(now)
			} else if class == idleRecord && l.client && l.adaptiveAccounts.Load() {
				rounds[n] = a.recentRound(now)
			}
		}
		a.mu.Unlock()
	}
	if measured < 2 || explore && slow*2 < measured {
		return nil
	}
	quantum := 10 * time.Millisecond
	if class == idleRecord {
		quantum = 5 * time.Millisecond
		if l.client && l.adaptiveAccounts.Load() {
			biasQuietWriters(routes, rounds[:len(routes)])
		}
	}
	if class == receiptBurst {
		// Rotate across all usable writers. Demote only clear outliers, and
		// leave the original bounded fallback to serve an all-busy grant.
		if measured < 3 {
			return nil
		}
		// Avoid concentrating receipts on a single writer just below a
		// bucket boundary. Treat all ordinary service as equal and preserve
		// rotation even when every writer has similar high latency.
		threshold := max(150*time.Millisecond, 3*sum/(2*time.Duration(measured)))
		for i := range routes {
			if routes[i].cost < threshold {
				routes[i].cost = 0
			} else {
				routes[i].cost = threshold
			}
		}
		quantum = threshold
	}
	return rankInteractive(routes, quantum, ranked)
}

// Caller holds the account lock. A slot approaching completion has a
// different cost from one that just took a long serialized command.
func (a *mailAccountState) publicationCost(class publicationClass, p *mailPipe, now time.Time, service time.Duration) time.Duration {
	switch class {
	case receiptBurst:
		return rc35FeedbackCost(service, p.rc35WriterUsed(), len(a.interactive), len(a.feedbackQueue))
	case idleRecord:
		return service + time.Duration(len(a.interactive)+len(p.interactiveTags))*max(20*time.Millisecond, service/2)
	}
	used := p.rc35WriterUsed()
	if a.link != nil && a.link.adaptiveAccounts.Load() && service >= 60*time.Millisecond && used == 1 && len(p.interactiveTags) == 1 {
		return nextControlCost(now, service, p.controlStarted.Load(), len(a.interactive))
	}
	cost := service + time.Duration(len(a.interactive)+used)*max(10*time.Millisecond, service/2)
	if len(a.feedbackQueue) > 0 {
		cost += max(5*time.Millisecond, service/4)
	}
	return cost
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

// Pinned RTT includes the return path and any common exit cost. Use only a
// bounded relative correction to the local APPEND score. Require at least
// four peers for comparison. Missing data, busy writers and exploration
// keep their ordinary treatment. No extra probes or hot-path allocations.
func biasQuietWriters(routes []interactiveRoute, rounds []time.Duration) {
	var values [20]time.Duration
	n := 0
	for _, r := range rounds {
		if r > 0 {
			values[n] = r
			n++
		}
	}
	if n < 5 {
		return
	}
	slices.Sort(values[:n])
	center := (values[(n-1)/2] + values[n/2]) / 2
	const bound = 15 * time.Millisecond
	for i, r := range rounds {
		if r <= 0 {
			continue
		}
		delta := r - center
		if delta > bound || delta < -bound {
			routes[i].cost = max(0, routes[i].cost+max(-bound, min(bound, delta/3)))
		}
	}
}
