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
		w.controlRTT > 180*time.Millisecond || w.controlRTT > w.controlBase+45*time.Millisecond ||
		w.bulkRTT > w.saturatedBase+100*time.Millisecond || sample > w.saturatedBase+100*time.Millisecond {
		return false
	}
	floor := w.homeProbe.ceiling * .75
	return w.rate >= floor && w.rateSampleMax >= floor && float64(w.acked) >= floor*elapsed.Seconds()
}
