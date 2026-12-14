package mailstream

import "time"

// publicationLimit is called with the session lock held. On slow links,
// both directions can fill a queue before there is a complete rate sample
// for the ordinary saturation guard. Limit new bulk DATA to 300 ms of
// measured delivery during recent reverse traffic. Keep at least 128 KiB
// available unless a stricter limit already applies. Neither the delivery
// estimate nor the priority and retransmission paths use this restriction.
func (s *Session) publicationLimit(now time.Time) int {
	w := &s.delivery
	limit := w.publicationAllowanceAt(now)
	if !w.adaptive || w.rc35 != nil || w.newBulkEpoch || w.rate <= 0 || w.rate >= 750_000 ||
		w.bulkRTT < 280*time.Millisecond || w.needsBulkEpoch(now) {
		return limit
	}
	stamp := s.duplexInput.Load()
	if stamp == 0 || !rc35Fresh(time.Unix(0, stamp), now, 500*time.Millisecond) {
		return limit
	}
	return min(limit, max(128<<10, int(w.rate*0.30)))
}
