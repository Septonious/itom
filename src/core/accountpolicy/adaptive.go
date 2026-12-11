package accountpolicy

import (
	"slices"
	"time"
)

const MinimumAccounts = 2

// IMAPMinimum is the fewest accounts the IMAP carrier serves under sustained
// congestion. Holding the full initial set on a saturated uplink adds IMAP
// round-trip overhead instead of capacity, so the controller sheds toward this
// floor. At the floor with congestion unrelieved the carrier layer promotes DNS
// to primary (CONGESTED_FLOOR) until the mail path is viable again.
const IMAPMinimum = 4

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
	// Severe is a resource/path fault, not merely an increased RTT.
	Severe                 bool
	Ready, BaselineSamples int
	Rate, Queue            int64
	// QualityAtMS is an endpoint-local observation identity, not a shared clock.
	QualityAtMS                                  int64
	AppRTT, CommandP95, PublicationP95, ExcessMS int64
}

type Decision struct {
	Target int
	Reason string
}

const (
	recentHealth      = 20 * time.Second
	trialMinimum      = 3 * time.Second
	trialDeadline     = 8 * time.Second
	congestedShedWait = 6 * time.Second
)

type Controller struct {
	healthy, bad                                                   int
	quietSince, changedAt, cooldown, demandSince, congestedSince   time.Time
	localDemandSince                                               time.Time
	localHealthyAt, peerHealthyAt                                  time.Time
	localQuality, peerQuality, trialLocalQuality, trialPeerQuality int64
	decisionLocalQuality, decisionPeerQuality                      int64
	trialFrom, trialTarget, trialWindows                           int
	trialAt                                                        time.Time
	trialRate, trialQueue, trialExcess                             int64
	trialCautious                                                  bool
}

// RememberLocal runs even if the latest authenticated peer report is reused.
// A repeated measurement cannot refresh its own healthy history.
func (p *Controller) RememberLocal(now time.Time, o Observation) {
	remember(now, o, &p.localQuality, &p.localHealthyAt)
	if o.Demand && o.Progress && o.Fresh && !o.Severe {
		if p.localDemandSince.IsZero() {
			p.localDemandSince = now
		}
	} else {
		p.localDemandSince = time.Time{}
	}
}

func remember(now time.Time, o Observation, last *int64, healthyAt *time.Time) {
	if o.Severe {
		*healthyAt = time.Time{}
		return
	}
	if !o.Fresh || o.Ready < MinimumAccounts {
		return
	}
	if o.QualityAtMS != 0 && o.QualityAtMS <= *last {
		return
	}
	*last = o.QualityAtMS
	if o.Healthy && !o.Congested {
		*healthyAt = now
	}
}

func recent(now, at time.Time) bool {
	return !at.IsZero() && !now.Before(at) && now.Sub(at) <= recentHealth
}

func (p *Controller) clearTrial() {
	p.trialFrom, p.trialTarget, p.trialWindows = 0, 0, 0
	p.trialAt = time.Time{}
	p.trialLocalQuality, p.trialPeerQuality = 0, 0
}

// congestionShed sheds below baseline toward IMAPMinimum once congestion with
// no progress has been sustained. The caller supplies the congestion signal, so
// both the fresh-peer path (Decide) and the stale-peer path (NoNewPeer) feed the
// same wall-clock timer: a saturated uplink that has stalled peer reporting
// still relieves itself. ok=false means defer to the normal decision.
func (p *Controller) congestionShed(now time.Time, current int, congested bool) (Decision, bool) {
	if congested {
		if p.congestedSince.IsZero() {
			p.congestedSince = now
		}
	} else {
		p.congestedSince = time.Time{}
	}
	if p.congestedSince.IsZero() || now.Sub(p.congestedSince) < congestedShedWait || now.Sub(p.changedAt) < 3*time.Second {
		return Decision{}, false
	}
	if current > IMAPMinimum {
		p.changedAt = now
		p.cooldown = now.Add(20 * time.Second)
		return Decision{max(IMAPMinimum, current-max(1, (current-IMAPMinimum+1)/2)), "CONGESTED_SHED"}, true
	}
	// At the floor and still congested: the mail path cannot clear the backlog.
	// Hold IMAP here and let the carrier layer make DNS primary.
	return Decision{current, "CONGESTED_FLOOR"}, true
}

func (p *Controller) rollback(now time.Time, ceiling int, reason string) Decision {
	from := p.trialFrom
	p.Abort(now)
	p.changedAt = now
	return Decision{min(ceiling, max(MinimumAccounts, from)), reason}
}

// Decide is called only for a new authenticated peer report, never a repeated
// sequence. The server owns grants; the policy cannot bypass spare eligibility.
// Bounded exploratory growth is distinct from healthy fast growth.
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
	p.RememberLocal(now, local)
	remember(now, peer, &p.peerQuality, &p.peerHealthyAt)
	demand := local.Demand || peer.Demand
	progress := local.Progress || peer.Progress
	fresh := local.Fresh && peer.Fresh && local.Ready >= current && peer.Ready >= current
	severe := local.Severe || peer.Severe
	healthy := fresh && local.Healthy && peer.Healthy && !local.Congested && !peer.Congested && !severe
	bad := local.Congested || peer.Congested || severe
	independent := (local.QualityAtMS == 0 || local.QualityAtMS > p.decisionLocalQuality) && (peer.QualityAtMS == 0 || peer.QualityAtMS > p.decisionPeerQuality)
	if independent && fresh {
		p.decisionLocalQuality, p.decisionPeerQuality = local.QualityAtMS, peer.QualityAtMS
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
	} else if !healthy {
		p.healthy = 0
	}
	if demand && progress && fresh && !severe {
		if p.demandSince.IsZero() {
			p.demandSince = now
			if !p.localDemandSince.IsZero() && p.localDemandSince.Before(now) {
				p.demandSince = p.localDemandSince
			}
		}
	} else {
		p.demandSince = time.Time{}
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
	excess := max(local.ExcessMS, peer.ExcessMS)
	if current > ceiling {
		p.Abort(now)
		p.changedAt = now
		return Decision{ceiling, "ENTITLEMENT_RECLAIM"}
	}
	if p.trialTarget != 0 {
		if current != p.trialTarget {
			p.Abort(now)
			return Decision{current, "TRIAL_SUPERSEDED"}
		}
		if p.trialAt.IsZero() {
			p.trialAt = now
			p.trialLocalQuality, p.trialPeerQuality = local.QualityAtMS, peer.QualityAtMS
			return Decision{current, "TRIAL_LEARN"}
		}
		if severe {
			return p.rollback(now, ceiling, "TRIAL_RESOURCE_ROLLBACK")
		}
		// Both endpoints must contribute new observations. Peer sequence alone
		// is not proof of a new latency sample.
		if fresh && (local.QualityAtMS == 0 || local.QualityAtMS > p.trialLocalQuality) && (peer.QualityAtMS == 0 || peer.QualityAtMS > p.trialPeerQuality) {
			p.trialWindows++
			p.trialLocalQuality, p.trialPeerQuality = local.QualityAtMS, peer.QualityAtMS
		}
		if now.Sub(p.trialAt) < trialMinimum {
			return Decision{current, "TRIAL_LEARN"}
		}
		if p.trialWindows < 2 || !fresh {
			if now.Sub(p.trialAt) >= trialDeadline {
				return p.rollback(now, ceiling, "TRIAL_EVIDENCE_ROLLBACK")
			}
			return Decision{current, "TRIAL_WAIT_QUALITY"}
		}
		// A short finished burst is not evidence of additional capacity.
		// With demand, require measured progress or queue relief and no new
		// material increase in relative latency. Never retain a failed trial.
		gain := p.trialRate > 0 && rate >= p.trialRate+p.trialRate/10
		relief := p.trialQueue > 0 && queue < p.trialQueue*9/10
		worse := excess > p.trialExcess+30 || (!p.trialCautious && p.bad >= 2)
		if worse || (demand && (!progress || (!gain && !relief))) {
			return p.rollback(now, ceiling, "TRIAL_ROLLBACK")
		}
		cautious := p.trialCautious
		p.clearTrial()
		p.changedAt = now
		if cautious {
			p.bad = 0
		}
		return Decision{current, "TRIAL_RETAINED"}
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
	// Sustained congestion with no progress: shed below the initial entitlement
	// toward the IMAP minimum. A stuck queue (backlog not draining) is the local
	// evidence that survives a saturated uplink; peer congestion corroborates it.
	if d, ok := p.congestionShed(now, current, !progress && (bad || (local.Rate == 0 && local.Queue > 0))); ok {
		return d
	}
	if demand && progress && fresh && !severe && current < ceiling && !now.Before(p.cooldown) && now.Sub(p.changedAt) >= 2*time.Second {
		fast := healthy && p.healthy >= 2
		// Keep independently observed pre-load health, but never confuse an
		// unknown baseline with a healthy one. Permit only +2 on a cautious
		// trial, after sustained demand and with bounded recent evidence.
		prior := recent(now, p.localHealthyAt) && recent(now, p.peerHealthyAt)
		unknown := !bad && (local.BaselineSamples < 5 || peer.BaselineSamples < 5)
		cautious := !p.demandSince.IsZero() && now.Sub(p.demandSince) >= time.Second && (prior || unknown)
		if fast || cautious {
			step, reason := 2, "EXPLORE_TRIAL"
			if fast {
				step, reason = max(2, (current+1)/2), "EXPAND_TRIAL"
			}
			next := min(ceiling, current+step)
			p.trialFrom, p.trialTarget = current, next
			p.trialAt = time.Time{}
			p.trialRate, p.trialQueue, p.trialExcess = rate, queue, excess
			p.trialCautious = !fast
			p.healthy = 0
			p.changedAt = now
			return Decision{next, reason}
		}
	}
	switch {
	case demand && !fresh:
		hold.Reason = "STALE_QUALITY"
	case severe:
		hold.Reason = "RESOURCE_PRESSURE"
	case demand && !progress:
		hold.Reason = "NO_PROGRESS"
	case demand && current >= ceiling:
		hold.Reason = "CAPACITY_LIMIT"
	case demand && now.Before(p.cooldown):
		hold.Reason = "COOLDOWN"
	case demand && (local.BaselineSamples < 5 || peer.BaselineSamples < 5):
		hold.Reason = "BASELINE_LEARNING"
	case bad:
		hold.Reason = "CONGESTED_HOLD"
	case demand:
		hold.Reason = "WAIT_QUALITY"
	}
	return hold
}

// NoNewPeer never grows a grant on missing/repeated reports. A committed
// trial has a wall-clock deadline even if the peer stops sending entirely.
func (p *Controller) NoNewPeer(now time.Time, current, ceiling int, expired bool, local Observation) Decision {
	reason := "PEER_UNCHANGED"
	if expired {
		reason = "PEER_EXPIRED"
		p.healthy = 0
		p.demandSince = time.Time{}
	}
	if p.trialTarget == 0 {
		// A stuck local queue is congestion evidence that does not need a fresh
		// peer, so the shed still fires while peer reports are missing/expired.
		if d, ok := p.congestionShed(now, current, !local.Progress && local.Rate == 0 && local.Queue > 0); ok {
			return d
		}
		return Decision{current, reason}
	}
	if current != p.trialTarget {
		p.Abort(now)
		return Decision{current, "TRIAL_SUPERSEDED"}
	}
	if p.trialAt.IsZero() {
		p.trialAt = now
	}
	if now.Sub(p.trialAt) >= trialDeadline {
		return p.rollback(now, ceiling, "TRIAL_EVIDENCE_ROLLBACK")
	}
	return Decision{current, reason}
}

// Rejected/aborted preparation must not hold the controller in a trial forever.
func (p *Controller) Abort(now time.Time) {
	p.clearTrial()
	p.healthy = 0
	p.cooldown = now.Add(20 * time.Second)
	p.demandSince = time.Time{}
}
