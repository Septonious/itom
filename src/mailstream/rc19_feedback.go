package mailstream

import "time"

// All state is session-mutex-owned. This is a bounded rate probe, not an
// unconditional larger window. Home starts at the old 16 MB/s cap.
const homeMaximumProbeRate = 32_000_000.0

type homeProbeState struct {
	ceiling float64
	healthyAt, controlSeen, stepAt time.Time
	raises, cuts uint64
	fastSample, headroom, loaded bool
}

func (p *homeProbeState) reset() {
	p.fastSample, p.headroom, p.loaded = false, false, false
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
	// Only a delivery interval with corroborating send and receive clocks
	// can use the lower threshold. Requiring 85% of the current pacing cap
	// after framing stalls discovery on unevenly distributed receipts.
	fast := w.fastHomeSample(sample, now)
	room := fast && w.controlRTT <= 100*time.Millisecond &&
		max(sample, w.bulkRTT) <= w.saturatedBase+50*time.Millisecond
	// One unusually fast setup reply can put normal interactive service
	// outside the baseline band. Accept moderate variation only with both
	// current rate clocks and low full-body delay. Keep the wide first
	// step exclusive to two observations with the tighter headroom.
	stable := fast && w.controlRTT <= 110*time.Millisecond &&
		w.controlRTT <= w.controlBase+60*time.Millisecond &&
		max(sample, w.bulkRTT) <= w.saturatedBase+75*time.Millisecond
	normal := w.controlRTT <= w.controlBase+max(45*time.Millisecond, w.controlBase/2)
	healthy := sample > 0 && controlFresh && w.bulkRTT > 0 && w.bulkRTT <= baseline+150*time.Millisecond &&
		((normal || stable) && w.rate >= p.ceiling*.85 || normal && room)
	if !healthy {
		p.healthyAt = time.Time{}
		return
	}
	if !w.controlAt.After(p.controlSeen) { return }
	loaded := normal && w.loadedHomeSample(sample, now)
	p.controlSeen = w.controlAt
	if p.healthyAt.IsZero() || now.Sub(p.healthyAt) > 750*time.Millisecond {
		p.healthyAt = now
		p.fastSample, p.headroom, p.loaded = fast, room && normal, loaded
		return
	}
	if now.Sub(p.healthyAt) < 200*time.Millisecond || (!p.stepAt.IsZero() && now.Sub(p.stepAt) < 500*time.Millisecond) { return }
	if p.ceiling < homeMaximumProbeRate {
		gain := 1.25
		if p.fastSample && fast {
			gain = 1.5
			// A 24 MB/s pacing cap cannot deliver 200 Mbps even without
			// framing. Permit one slightly wider first step only when
			// current DATA and CONTROL both have spare delay headroom.
			// Flight is still limited by the delivered rate, not this cap.
			if p.ceiling == rc5HomePacingCeiling && p.headroom && room && normal {
				gain = 1.65
			}
		}
		// At full demand, two corroborated intervals can use the same
		// bounded discovery step even if a CONTROL reply straddles the
		// rate clock. Never infer spare room from peak rate alone.
		if p.loaded && loaded {
			gain = max(gain, 1.65)
		}
		p.ceiling = min(homeMaximumProbeRate, p.ceiling*gain)
		p.stepAt = now
		p.raises++
	}
	p.healthyAt = time.Time{}
}

// A fresh control reply may precede the rate window by less than one
// command round. The caller still requires two distinct observations.
// Keep the full-flight ceiling and the ordinary cut path unchanged.
func (w *deliveryWindow) loadedHomeSample(sample time.Duration, now time.Time) bool {
	elapsed := now.Sub(w.start)
	if w.pacer.guarded || w.bulkFlight < 2*initialDeliveryWindow ||
		elapsed < 250*time.Millisecond || elapsed > 400*time.Millisecond ||
		!w.bulkSampleAt.Equal(now) || w.controlAt.Before(w.start.Add(-100*time.Millisecond)) ||
		w.controlRTT <= 0 || w.controlRTT > 120*time.Millisecond ||
		w.saturatedBase > 225*time.Millisecond || max(sample, w.bulkRTT) > w.saturatedBase+90*time.Millisecond {
		return false
	}
	floor := w.homeProbe.ceiling * .85
	return w.rate >= floor && w.rateSampleMax >= floor && float64(w.acked) >= floor*elapsed.Seconds()
}

// Only accelerate the existing paced probe after two independently timed
// healthy rounds. Check this interval as well as the one-second rate peak:
// a radio rate collapse can leave the latter high for another second.
// The delivery allowance, physical reservations and 32 MB/s cap still apply.
func (w *deliveryWindow) fastHomeSample(sample time.Duration, now time.Time) bool {
	elapsed := now.Sub(w.start)
	if sample <= 0 || w.controlRTT <= 0 || w.pacer.guarded || elapsed < 250*time.Millisecond || elapsed > 500*time.Millisecond ||
		!w.bulkSampleAt.Equal(now) || w.controlAt.Before(w.start) ||
		w.controlRTT > 125*time.Millisecond || w.saturatedBase > 250*time.Millisecond ||
		sample > w.saturatedBase+100*time.Millisecond || w.bulkRTT > w.saturatedBase+100*time.Millisecond {
		return false
	}
	floor := w.homeProbe.ceiling * .75
	return w.rate >= floor && w.rateSampleMax >= floor && float64(w.acked) >= floor*elapsed.Seconds()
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
