package mailstream

import "time"

// An isolated delayed receipt currently holds the control brake for two
// seconds. Reopen discovery earlier only on independent evidence from the
// existing DATA and control clocks. Owned by Session.mu, per bulk epoch.
type receiptRecovery struct {
	held, progress, healthy time.Time
	deferrals               uint64
}

func (w *deliveryWindow) holdControl(sample time.Duration, now time.Time) {
	w.controlSlowUntil = now.Add(2 * time.Second)
	w.recovery = receiptRecovery{}
	// A severe stall, a preexisting shared queue or idle traffic keeps
	// the full hold. A second observation cannot shorten a severe hold.
	if sample >= 2*time.Second {
		w.severeUntil = w.controlSlowUntil
	}
	if w.adaptive && !now.Before(w.severeUntil) && !now.Before(w.queueGuardUntil) &&
		w.bulkFlight > 0 && w.saturatedBase > 0 && w.rate > 0 {
		w.recovery = receiptRecovery{held: now, deferrals: w.pacer.deferrals}
	}
}

// Called once per measured interval before advancing the short peak.
// A deferred pacer, like a full flight window, proves unsatisfied demand.
// An ACK train alone cannot prove spare capacity.
func (w *deliveryWindow) noteRecoveryInterval(rate float64, sample time.Duration, now time.Time, marked bool) {
	r := &w.recovery
	if r.held.IsZero() {
		return
	}
	if !now.Before(w.controlSlowUntil) || now.Before(r.held) || now.Before(w.queueGuardUntil) {
		*r = receiptRecovery{}
		return
	}
	limited := w.limited || w.pacer.deferrals > r.deferrals
	r.deferrals = w.pacer.deferrals
	if !limited || w.start.Before(r.held) || now.Sub(w.start) > 750*time.Millisecond ||
		!marked || w.acked < maxPayload || w.rateSampleMax <= 0 || rate < .75*w.rate ||
		!w.recoveredData(sample) {
		r.progress, r.healthy = time.Time{}, time.Time{}
		return
	}
	r.progress = now
}

func (w *deliveryWindow) recoveredData(sample time.Duration) bool {
	bound := max(w.base, w.saturatedBase) + 80*time.Millisecond
	return w.saturatedBase > 0 && sample > 0 && sample <= bound && w.bulkRTT > 0 && w.bulkRTT <= bound
}

func (w *deliveryWindow) recoverControl(sample time.Duration, now time.Time) {
	r := &w.recovery
	if r.held.IsZero() {
		return
	}
	if !now.Before(w.controlSlowUntil) || now.Before(w.queueGuardUntil) || now.Before(r.held) {
		*r = receiptRecovery{}
		return
	}
	if w.bulkFlight <= 0 || r.progress.IsZero() || now.Before(r.progress) ||
		now.Sub(r.progress) > 750*time.Millisecond || !w.recoveredData(w.bulkRTT) ||
		w.controlBase <= 0 || sample <= 0 || sample >= 400*time.Millisecond ||
		sample > w.controlBase+max(45*time.Millisecond, w.controlBase/3) {
		r.healthy = time.Time{}
		return
	}
	if r.healthy.IsZero() || now.Before(r.healthy) || now.Sub(r.healthy) > 750*time.Millisecond {
		r.healthy = now
		return
	}
	if now.Sub(r.healthy) >= 150*time.Millisecond && now.Sub(r.held) >= 500*time.Millisecond {
		// No credit grant, pacer reset, extra probe or synthetic rate sample.
		w.controlSlowUntil = now
		w.receiptRecoveries++
		*r = receiptRecovery{}
	}
}
