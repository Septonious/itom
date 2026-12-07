package mailstream

import "time"

// All state is session-mutex-owned. This is a bounded rate probe, not an
// unconditional larger window. Home starts at the old 16 MB/s cap.
const homeMaximumProbeRate = 32_000_000.0

type homeProbeState struct {
	ceiling float64
	healthyAt, controlSeen, stepAt time.Time
	raises, cuts uint64
}

func (p *homeProbeState) reset() {
	p.ceiling = 0
	p.healthyAt, p.controlSeen, p.stepAt = time.Time{}, time.Time{}, time.Time{}
}

func (w *deliveryWindow) homeRateCeiling() float64 {
	return max(rc5HomePacingCeiling, w.homeProbe.ceiling)
}

func (w *deliveryWindow) freshControl(now time.Time) bool {
	return w.controlBase > 0 && !w.controlAt.IsZero() && !now.Before(w.controlAt) &&
		now.Sub(w.controlAt) <= 750*time.Millisecond
}

func (w *deliveryWindow) observeHomeRate(sample time.Duration, now time.Time) {
	p := &w.homeProbe
	if !w.homeBudgetActive() {
		p.reset()
		return
	}
	if p.ceiling == 0 { p.ceiling = rc5HomePacingCeiling }
	baseline := max(w.base, w.saturatedBase)
	controlFresh := w.freshControl(now)
	bothInflated := controlFresh && w.controlRTT > w.controlBase+max(60*time.Millisecond, w.controlBase/2) &&
		w.bulkRTT > baseline+max(140*time.Millisecond, baseline/2)
	guard := now.Before(w.controlSlowUntil) || now.Before(w.queueGuardUntil)
	stale := !w.controlAt.IsZero() && now.Sub(w.controlAt) > 1500*time.Millisecond
	if guard || bothInflated || stale {
		p.healthyAt = time.Time{}
		if p.ceiling > rc5HomePacingCeiling && (p.stepAt.IsZero() || now.Sub(p.stepAt) >= 500*time.Millisecond) {
			p.ceiling = max(rc5HomePacingCeiling, p.ceiling*.75)
			p.stepAt = now
			p.cuts++
		}
		return
	}
	// The rate sample must be near the current cap, with a real DATA receipt
	// and a fresh independent CONTROL sample. A sparse or duplicated control
	// callback cannot be counted as two observations.
	healthy := sample > 0 && controlFresh && w.controlRTT <= w.controlBase+max(45*time.Millisecond, w.controlBase/2) &&
		w.bulkRTT > 0 && w.bulkRTT <= baseline+150*time.Millisecond && w.rate >= p.ceiling*.85
	if !healthy {
		p.healthyAt = time.Time{}
		return
	}
	if !w.controlAt.After(p.controlSeen) { return }
	p.controlSeen = w.controlAt
	if p.healthyAt.IsZero() || now.Sub(p.healthyAt) > 750*time.Millisecond {
		p.healthyAt = now
		return
	}
	if now.Sub(p.healthyAt) < 200*time.Millisecond || (!p.stepAt.IsZero() && now.Sub(p.stepAt) < 500*time.Millisecond) { return }
	if p.ceiling < homeMaximumProbeRate {
		p.ceiling = min(homeMaximumProbeRate, p.ceiling*1.25)
		p.stepAt = now
		p.raises++
	}
	p.healthyAt = time.Time{}
}

// Keep the existing guard entry and maximum hold. Recover early only after
// two independently timed healthy CONTROL observations and a healthy
// fresh full-body DATA round after activation; an isolated quick PING cannot release the queue.
func (w *deliveryWindow) observeQueueRecovery(sample time.Duration, now time.Time) {
	if !now.Before(w.queueGuardUntil) || w.queueGuardSince.IsZero() {
		w.queueHealthyAt = time.Time{}
		return
	}
	baseline := max(w.base, w.saturatedBase)
	if !w.adaptive || w.saturatedBase == 0 || w.controlBase == 0 ||
		!w.freshGuardData(now) || w.bulkRTT <= 0 ||
		now.Before(w.controlSlowUntil) || sample <= 0 ||
		sample > w.controlBase+max(45*time.Millisecond, w.controlBase/3) ||
		w.bulkRTT > baseline+max(100*time.Millisecond, baseline/4) {
		w.queueHealthyAt = time.Time{}
		return
	}
	if w.queueHealthyAt.IsZero() || now.Before(w.queueHealthyAt) || now.Sub(w.queueHealthyAt) > 750*time.Millisecond {
		w.queueHealthyAt = now
		return
	}
	if now.Sub(w.queueHealthyAt) >= 150*time.Millisecond && now.Sub(w.queueGuardSince) >= 500*time.Millisecond {
		w.queueGuardUntil = now
		w.queueHealthyAt, w.queueEvidenceAt = time.Time{}, time.Time{}
		w.queueGuardRecoveries++
		// Keep smooth pacing for the burst. Only the temporary cap is lifted.
	}
}

func (w *deliveryWindow) lowQueueAt(now time.Time) bool {
	if now.Before(w.controlSlowUntil) || now.Before(w.queueGuardUntil) { return false }
	if w.bulkRTT <= w.base+250*time.Millisecond { return true }
	// The smallest fragment is not the full-body path baseline. Permit
	// normal ACK-clocked growth if the full round and independent control
	// path are both healthy, never on a stale control sample alone.
	return w.rate >= 1_500_000 && w.saturatedBase > 0 && w.freshControl(now) &&
		w.controlRTT <= w.controlBase+max(45*time.Millisecond, w.controlBase/3) &&
		w.bulkRTT <= w.saturatedBase+80*time.Millisecond
}
