package mailstream

import "time"

// RC10 acknowledged only the first physical copy of a tiny DATA record
// within 250ms. Key a much smaller direct-mapped cache by the complete
// authenticated sequence. Eviction costs one redundant receipt, never
// data or a legitimate retry. Only the single receive loop accesses it.
type smallReceipts [128]struct {
	seq uint64
	at  time.Time
}

func (r *smallReceipts) needed(seq uint64, duplicate bool, now time.Time) bool {
	entry := &r[seq%uint64(len(r))]
	if duplicate && entry.seq == seq && !entry.at.IsZero() && !now.Before(entry.at) && now.Sub(entry.at) < 250*time.Millisecond {
		return false
	}
	// No subsequent frame can be read until receipt enqueue succeeds
	// or this receive loop exits. Suppression never extends this timestamp.
	entry.seq, entry.at = seq, now
	return true
}
