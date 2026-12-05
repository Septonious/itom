package mailstream

import "time"

// Experimental all-ready-account quiet-path selection. Neither duplicate
// publication nor a new probe is introduced; loaded class isolation is unchanged.
func (l *compactApplicationLink) quietInteractiveRank(w compactApplicationWork, now time.Time) bool {
	return l.io.tuning.quietInteractiveRanking && l.io.tuning.reference == nil && !l.capacity.cellular && l.bufferedBulk.Load() == 0 && now.Sub(l.lastBulkActivity) >= time.Second && (w.class == compactEstablishedClass || w.probeKind == "session_ping" || w.probeKind == "session_pong")
}

func quietPathRTT(l *compactIOLane, now time.Time) time.Duration {
	if l.probeRTT > 0 && !l.probeAt.IsZero() && now.Sub(l.probeAt) >= 0 && now.Sub(l.probeAt) < 10*time.Second {
		return l.probeRTT
	}
	if l.receiptRTT > 0 {
		return l.receiptRTT
	}
	return 200 * time.Millisecond
}
