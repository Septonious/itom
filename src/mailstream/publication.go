package mailstream

import "time"

const (
	slowDeliveryCeiling = 1_700_000
	sharedQueueMinRate  = 1_500_000
	queueMargin         = 50 * time.Millisecond
)

// Leave room for one full round of mail delivery. A slow FETCH is part
// of the baseline. Trimming to the control minimum starves slow readers.
func (w *deliveryWindow) queueHorizon() time.Duration {
	// Both minimum clocks must leave room below the 200 ms target.
	// Allow two legs of that spare time, up to the old 500 ms floor.
	// This limits self-throttling from short delivery windows as
	// propagation varies. A slow minimum on either side keeps the
	// tighter guard. The independent application credit still applies.
	floor := 300 * time.Millisecond
	if base := max(w.base, w.controlBase); w.base > 0 && w.controlBase > 0 && base < 200*time.Millisecond {
		floor += min(200*time.Millisecond, 2*(200*time.Millisecond-base))
	}
	return max(floor, max(w.base, w.saturatedBase)+queueMargin)
}

// Session dispatch must enforce the new-epoch limit before sending anything.
// allowanceAt remains a view of the existing epoch for estimator arithmetic.
func (w *deliveryWindow) publicationAllowanceAt(now time.Time) int {
	if w.needsBulkEpoch(now) {
		if w.rc35 != nil {
			return w.rc35.initialWindow(now)
		}
		if hint := w.resumeAt(now); hint.window > 0 {
			return hint.window
		}
		return initialDeliveryWindow
	}
	limit := w.allowanceAt(now)
	if !w.adaptive || w.newBulkEpoch || w.rc35 != nil || w.rate <= 0 || w.saturatedBase <= 0 {
		return limit
	}

	// A publication can release another full flight before the two independent
	// observations required for a persistent shared-queue guard arrive. Limit
	// only new DATA while both clocks show current inflation. Never cut the
	// learned limit, outstanding debt, or the rate estimate on this signal.
	fresh := w.freshControl(now) && w.freshBulk(now)
	pressure := fresh && w.controlRTT > w.controlBase+max(60*time.Millisecond, w.controlBase/2)
	baseline := max(w.base, w.saturatedBase)
	if pressure && w.rate >= sharedQueueMinRate && w.bulkRTT > baseline+queueMargin {
		horizon := w.queueHorizon()
		limit = min(limit, max(initialDeliveryWindow, int(w.rate*horizon.Seconds())))
	} else if fresh && w.rate >= 8_000_000 && !w.homeBudgetActive() &&
		w.saturatedBase <= 300*time.Millisecond && w.bulkRTT > baseline+queueMargin/2 &&
		w.controlRTT > w.controlBase+max(45*time.Millisecond, w.controlBase/3) {
		// During ramp-up the measured rate can be just below the home
		// threshold while the model permits more than a second in flight.
		// Trim only the next publication when both delay clocks are rising.
		// Preserve one full round plus more headroom than the home cap.
		horizon := baseline + 150*time.Millisecond
		limit = min(limit, max(initialDeliveryWindow, int(w.rate*horizon.Seconds())))
	}

	// The initial 512 KiB alone can queue over a second at 3 Mbps. Retain
	// the slow-link floor of four framed records. The additional reduction
	// requires a measured DATA path that fits inside the shorter budget.
	if w.rate < slowDeliveryCeiling && w.saturatedBase >= 400*time.Millisecond && w.bulkRTT >= 380*time.Millisecond {
		const floor = 4*maxPayload + 1024
		horizon := 650 * time.Millisecond
		// On a cold start the first control sample can already include the
		// initial flight. Reserve 80 ms below the 400 ms usability limit,
		// still requiring independent, current DATA inflation.
		if (pressure || fresh && w.controlRTT > 320*time.Millisecond) &&
			w.base > 0 && w.base <= 400*time.Millisecond && w.bulkRTT > w.base+queueMargin {
			horizon = 500 * time.Millisecond
		}
		limit = min(limit, max(floor, int(w.rate*horizon.Seconds())))
	}
	return limit
}

func (w *deliveryWindow) freshBulk(now time.Time) bool {
	return !w.bulkSampleAt.IsZero() && !now.Before(w.bulkSampleAt) &&
		now.Sub(w.bulkSampleAt) <= 750*time.Millisecond
}
