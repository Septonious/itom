package accountpolicy

import (
	"slices"
	"time"
)

const MinimumAccounts = 2

// Baseline is the fair initial entitlement, not an instruction to tear down
// established healthy lanes. Admission order is the server's configured order.
func Baseline(n, position int, ceiling int) int {
	if n < MinimumAccounts || (ceiling != 0 && ceiling < MinimumAccounts) {
		return 0
	}
	cap := n
	if ceiling > 0 {
		cap = min(cap, ceiling)
	}
	count := (n + 1) / 2
	if position == 1 {
		count = n - count
	}
	if position > 1 {
		count = (n + position) / (position + 1)
	}
	return min(cap, max(MinimumAccounts, count))
}

// AdaptiveBaselines retains admission-order preferences, uses exclusive lanes
// first, and shares only if necessary to meet an entitlement. The caller has
// already reserved a provider-safe session slot for each identity, including
// its maximum possible per-account role count. No identities are duplicated.
func AdaptiveBaselines(accounts, users []string, previous map[string][]string, ceilings map[string]int) map[string][]string {
	return AdaptiveBaselinesForScope(accounts, users, previous, ceilings, nil)
}

// Scope is the authenticated enabled-account intersection, not a credential claim.
func AdaptiveBaselinesForScope(accounts, users []string, previous map[string][]string, ceilings map[string]int, scope map[string][]string) map[string][]string {
	valid := map[string]bool{}
	ordered := []string{}
	for _, a := range accounts {
		if a != "" && !valid[a] {
			valid[a] = true
			ordered = append(ordered, a)
		}
	}
	result := map[string][]string{}
	counts := map[string]int{}
	load := map[string]int{}
	admitted := []string{}
	for _, u := range users {
		if u == "" {
			continue
		}
		if _, ok := counts[u]; ok {
			continue
		}
		n := len(ordered)
		if ids, ok := scope[u]; ok {
			n = 0
			for _, a := range ordered {
				if slices.Contains(ids, a) {
					n++
				}
			}
		}
		counts[u] = Baseline(n, len(admitted), ceilings[u])
		admitted = append(admitted, u)
		result[u] = []string{}
	}
	eligible := func(u, a string) bool {
		ids, restricted := scope[u]
		return valid[a] && (!restricted || slices.Contains(ids, a))
	}
	add := func(u, a string) { result[u] = append(result[u], a); load[a]++ }
	// Preserve existing exclusive assignments before allocating unused slots.
	for _, u := range admitted {
		for _, a := range previous[u] {
			if len(result[u]) == counts[u] {
				break
			}
			if eligible(u, a) && load[a] == 0 {
				add(u, a)
			}
		}
	}
	for _, u := range admitted {
		for _, a := range ordered {
			if len(result[u]) == counts[u] {
				break
			}
			if eligible(u, a) && load[a] == 0 {
				add(u, a)
			}
		}
	}
	for _, u := range admitted {
		for len(result[u]) < counts[u] {
			best := ""
			for _, a := range ordered {
				if eligible(u, a) && !slices.Contains(result[u], a) && (best == "" || load[a] < load[best]) {
					best = a
				}
			}
			if best == "" {
				break
			}
			add(u, best)
		}
	}
	return result
}

// Observation contains one independent observation window. Rates are useful
// delivered-byte deltas per second, not provider socket or APPEND counts.
// Unknown quality is never treated as healthy. Bearer isn't an input.
type Observation struct {
	Demand, Progress, Healthy, Congested, Fresh, Quiet bool
	Ready                                              int
	Rate                                               int64
	Queue                                              int64
}

type Decision struct {
	Target int
	Reason string
}

type Controller struct {
	healthy, bad                    int
	quietSince, changedAt, cooldown time.Time
	trialFrom, trialTarget          int
	trialAt                         time.Time
	trialRate, trialQueue           int64
}

// Decide is run by a serialized server owner only after an acknowledged
// membership change. A trial is evaluated on actual committed readiness.
// Never deliberately command fewer than two accounts or expand on stale data.
func (p *Controller) Decide(now time.Time, current, baseline, ceiling int, local, peer Observation, changing bool) Decision {
	hold := Decision{current, "HOLD"}
	if current < MinimumAccounts || ceiling < MinimumAccounts {
		return Decision{current, "DEGRADED"}
	}
	baseline = min(ceiling, max(MinimumAccounts, baseline))
	if changing {
		p.healthy = 0
		return Decision{current, "TRANSITION"}
	}
	demand := local.Demand || peer.Demand
	progress := local.Progress || peer.Progress
	fresh := local.Fresh && peer.Fresh && local.Ready >= MinimumAccounts && peer.Ready >= MinimumAccounts
	healthy := fresh && local.Healthy && peer.Healthy && !local.Congested && !peer.Congested
	bad := local.Congested || peer.Congested
	if healthy {
		p.healthy++
	} else {
		p.healthy = 0
	}
	if bad {
		p.bad++
	} else {
		p.bad = 0
	}
	if !demand && local.Quiet && peer.Quiet && fresh {
		if p.quietSince.IsZero() {
			p.quietSince = now
		}
	} else {
		p.quietSince = time.Time{}
	}
	rate := local.Rate + peer.Rate
	queue := local.Queue + peer.Queue
	if p.trialTarget != 0 {
		if current != p.trialTarget {
			// Caller only evaluates acknowledged stable membership. A new
			// user, ceiling, or repair can supersede an expansion trial.
			// Do not wait forever for a revoked grant.
			p.Abort(now)
			return Decision{current, "TRIAL_SUPERSEDED"}
		}
		if p.trialAt.IsZero() {
			p.trialAt = now
			return Decision{current, "TRIAL_LEARN"}
		}
		if now.Sub(p.trialAt) < 3*time.Second {
			return Decision{current, "TRIAL_LEARN"}
		}
		// No demand after a short burst is not proof of failure; return extras
		// after quiet hysteresis. With continuing demand, retain only progress or
		// queue relief without a congested observation.
		failed := p.bad >= 2 || (fresh && demand && p.trialRate > 0 && rate < p.trialRate+p.trialRate/10 && queue >= p.trialQueue*9/10)
		from := p.trialFrom
		p.trialFrom, p.trialTarget = 0, 0
		p.trialAt = time.Time{}
		if failed {
			p.cooldown = now.Add(20 * time.Second)
			p.changedAt = now
			return Decision{max(baseline, from), "TRIAL_ROLLBACK"}
		}
	}
	if current > ceiling {
		p.changedAt = now
		return Decision{ceiling, "ENTITLEMENT_RECLAIM"}
	}
	if p.bad >= 3 && current > baseline && now.Sub(p.changedAt) >= 3*time.Second {
		p.changedAt = now
		p.cooldown = now.Add(20 * time.Second)
		return Decision{max(baseline, current-max(1, (current-baseline+1)/2)), "CONGESTED_EXTRAS"}
	}
	if current > baseline && !p.quietSince.IsZero() && now.Sub(p.quietSince) >= 30*time.Second && now.Sub(p.changedAt) >= 10*time.Second {
		p.changedAt = now
		return Decision{max(baseline, current-2), "IDLE_RETURN"}
	}
	if current < baseline && healthy && p.healthy >= 2 {
		p.changedAt = now
		return Decision{min(baseline, current+max(2, current/2)), "RESTORE_BASELINE"}
	}
	if demand && progress && healthy && p.healthy >= 2 && current < ceiling && !now.Before(p.cooldown) && now.Sub(p.changedAt) >= 2*time.Second {
		next := min(ceiling, current+max(2, (current+1)/2))
		p.trialFrom, p.trialTarget = current, next
		p.trialAt = time.Time{}
		p.trialRate, p.trialQueue = rate, queue
		p.healthy = 0
		p.changedAt = now
		return Decision{next, "EXPAND_TRIAL"}
	}
	if demand && !fresh {
		hold.Reason = "STALE_QUALITY"
	} else if demand && !progress {
		hold.Reason = "NO_PROGRESS"
	} else if bad {
		hold.Reason = "CONGESTED_HOLD"
	}
	return hold
}

// Rejected/aborted preparation must not hold the controller in a trial forever.
func (p *Controller) Abort(now time.Time) {
	p.trialFrom, p.trialTarget = 0, 0
	p.trialAt = time.Time{}
	p.healthy = 0
	p.cooldown = now.Add(20 * time.Second)
}
