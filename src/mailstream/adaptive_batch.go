package mailstream

import "time"

// The pacing quantum and the writer's container must agree. Keep the
// decision on each queued record so an intervening rate change cannot
// promote an older retry or combine two different publication budgets.
func (m mailWork) batchLimits() (int, int) {
	if m.expanded && !m.control {
		return maxBulkMailPlain, maxBulkMailPackets
	}
	return maxMailPlain, 16
}

// Grow the DATA batch only on a measured, active flight with recent
// independent receipts. The flight allowance and pacing rate are
// unchanged. Admission, storage and tag limits still apply per writer.
func (w *deliveryWindow) pacedPublication(n int, fresh bool, now time.Time) (expanded, ready bool) {
	pace := w.pacingRate(now)
	if fresh && w.canExpandBatch(now, pace) {
		return true, w.pacer.readyLimit(n, pace, now, maxBulkMailPlain)
	}
	return false, w.pacer.ready(n, pace, now)
}

func (w *deliveryWindow) canExpandBatch(now time.Time, pace float64) bool {
	return maxBulkMailPlain > maxMailPlain && w.adaptive && w.rc35 == nil && !w.newBulkEpoch &&
		pace >= 10_000_000 && w.rate >= 8_000_000 && w.saturatedBase > 0 && w.saturatedBase <= 300*time.Millisecond &&
		w.freshControl(now) && w.freshBulk(now) && w.controlRTT > 0 &&
		w.controlRTT <= min(300*time.Millisecond, w.controlBase+125*time.Millisecond) &&
		w.bulkRTT > 0 && w.bulkRTT <= w.saturatedBase+150*time.Millisecond &&
		!now.Before(w.controlSlowUntil) && !now.Before(w.queueGuardUntil)
}
