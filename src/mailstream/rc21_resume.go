package mailstream

import "time"

// A recently measured fast path can restart conservatively after an idle
// interval. Never turn a historical peak into fresh throughput evidence.
// This hint is session-local and requires a fresh independent CONTROL sample.
type resumeHint struct {
	window int
	rate float64
	baseline time.Duration
}

func (w *deliveryWindow) resumeAt(now time.Time) resumeHint {
	if !w.homeBudgetActive() || w.homeProbe.ceiling < 20_000_000 ||
		w.last.IsZero() || now.Before(w.last) || now.Sub(w.last) > 30*time.Second ||
		!w.freshControl(now) || w.controlRTT > w.controlBase+max(45*time.Millisecond,w.controlBase/3) ||
		now.Before(w.controlSlowUntil) || now.Before(w.queueGuardUntil) || w.pacer.guarded ||
		w.bulkRTT <= 0 || w.bulkRTT > max(w.base,w.saturatedBase)+100*time.Millisecond {
		return resumeHint{}
	}
	rate := min(16_000_000.0,w.rate*.65)
	window := min(2<<20,w.limit,int(rate*(w.saturatedBase+50*time.Millisecond).Seconds()))
	if window <= initialDeliveryWindow { return resumeHint{} }
	return resumeHint{window,rate,w.saturatedBase}
}

// The hint only changes the initial publication budget. After actual new
// receipts the independent delivery clocks train capacity as before.
func (w *deliveryWindow) beginResume(now time.Time, hint resumeHint) {
	w.resume = hint
	w.resumeAtTime = now
	if hint.window != 0 { w.warmRestarts++ }
}

func (w *deliveryWindow) resumeValid(now time.Time) bool {
	return w.resume.window > 0 && !now.Before(w.resumeAtTime) && now.Sub(w.resumeAtTime) <= time.Second &&
		!now.Before(w.controlSlowUntil) && !now.Before(w.queueGuardUntil) &&
		w.freshControl(now) && w.controlRTT <= w.controlBase+max(45*time.Millisecond,w.controlBase/3)
}

// The last DATA sample must have arrived after guard activation. A drained
// flight is not evidence of congestion: requiring a large outstanding flight
// to release a cap prevents recovery precisely when the drain succeeded.
func (w *deliveryWindow) freshGuardData(now time.Time) bool {
	return !w.bulkSampleAt.IsZero() && w.bulkSampleAt.After(w.queueGuardSince) && !now.Before(w.bulkSampleAt) &&
		now.Sub(w.bulkSampleAt) <= max(750*time.Millisecond,2*w.saturatedBase)
}

// This predicate is used before the first publication as well as after its
// admission. It must not infer idle from delayed callbacks with active flight.
func (w *deliveryWindow) needsBulkEpoch(now time.Time) bool {
	return w.adaptive && !w.newBulkEpoch && w.bulkFlight == 0 &&
		(w.last.IsZero() || now.Sub(w.last) > max(time.Second, 4*w.base))
}

const slowDeliveryCeiling = 1_700_000

// Session dispatch must enforce the new-epoch limit before sending anything.
// allowanceAt remains a view of the existing epoch for estimator arithmetic.
func (w *deliveryWindow) publicationAllowanceAt(now time.Time) int {
	if w.rc35 != nil && w.needsBulkEpoch(now) {return w.rc35.initialWindow(now)}
	if w.needsBulkEpoch(now) {
		hint := w.resumeAt(now)
		if hint.window > 0 { return hint.window }
		return initialDeliveryWindow
	}
	limit := w.allowanceAt(now)
	// The initial 512 KiB alone can queue over a second at 3 Mbps. The
	// high-rate queue guard cannot observe that link. Require both a full
	// byte-weighted slow sample and current delay before trimming new DATA.
	// Keep four full records plus framing, and leave the measured window
	// intact so a faster receipt clock can reopen it immediately.
	if w.adaptive && w.rc35 == nil && !w.newBulkEpoch && w.rate > 0 && w.rate < slowDeliveryCeiling &&
		w.saturatedBase >= 400*time.Millisecond && w.bulkRTT >= 380*time.Millisecond {
		const floor = 4*maxPayload + 1024
		return min(limit, max(floor, int(w.rate*0.65)))
	}
	return limit
}
