package mailstream

import "time"

// An ordinary step can stall one rung from the measured rate on a longer
// path with irregular receipts. Require a current send AND receive interval
// near the ceiling. This only authorizes the ordinary step, never a fast
// start, additional flight time or lifting a queue guard.
func (w *deliveryWindow) steadyHomeSample(sample time.Duration, now time.Time) bool {
	elapsed := now.Sub(w.start)
	if !w.limited || w.pacer.guarded || elapsed < 250*time.Millisecond || elapsed > 500*time.Millisecond ||
		!w.bulkSampleAt.Equal(now) || w.controlAt.Before(w.start) || w.controlRTT <= 0 ||
		w.bulkRTT > w.saturatedBase+100*time.Millisecond || sample > w.saturatedBase+100*time.Millisecond {
		return false
	}
	floor := w.homeProbe.ceiling * .75
	if w.controlRTT > min(180*time.Millisecond, w.controlBase+45*time.Millisecond) {
		// RC15 could fill the first flight for several seconds at 186 ms
		// CONTROL. Require stronger evidence on both clocks for this band.
		if w.homeProbe.ceiling != rc5HomePacingCeiling ||
			w.controlRTT > min(200*time.Millisecond, w.controlBase+75*time.Millisecond) {
			return false
		}
		floor = rc5HomePacingCeiling * .80
	}
	return w.rate >= floor && w.rateSampleMax >= floor && float64(w.acked) >= floor*elapsed.Seconds()
}

// A pacer can hold back queued packets before the flight limit is reached.
// On the initial 128 Mbps step, accept modest control jitter only when both
// current rate clocks fill the cap and DATA latency stays within its baseline.
// This cannot authorize a larger flight or the accelerated step on its own.
func (w *deliveryWindow) pacedHomeSample(sample time.Duration, now time.Time) bool {
	elapsed := now.Sub(w.start)
	if w.pacer.guarded || elapsed < 250*time.Millisecond || elapsed > 500*time.Millisecond ||
		!w.bulkSampleAt.Equal(now) || w.controlAt.Before(w.start) || w.controlRTT <= 0 ||
		w.controlRTT > min(200*time.Millisecond, w.controlBase+75*time.Millisecond) ||
		max(sample, w.bulkRTT) > w.saturatedBase {
		return false
	}
	const floor = rc5HomePacingCeiling * .90
	return w.rate >= floor && w.rateSampleMax >= floor && float64(w.acked) >= floor*elapsed.Seconds()
}
