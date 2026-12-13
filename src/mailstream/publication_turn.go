package mailstream

import "time"

const maxBulkCoalesce = 8 * time.Millisecond

// A pacing gap can outlive the writer's coalescing deadline. Carrying its
// partial turn into the next quantum then routes a small suffix to the old
// writer and splits every subsequent quantum. Only reset the routing hint.
// The writer owns the queued packets, tags and physical reservations.
func (l *IMAPLink) startBulkTurn(now time.Time) int {
	last := l.lastBulk.Swap(now.UnixNano())
	gap := now.Sub(time.Unix(0, last))
	if last == 0 || gap > time.Second {
		l.bulkStartupBytes = initialDeliveryWindow
		l.bulkBytes, l.bulkPackets = 0, 0
	} else if gap > maxBulkCoalesce && l.bulkStartupBytes <= 0 && l.bulkPackets > 0 && l.adaptiveAccounts.Load() {
		l.bulkAccount = (l.bulkAccount + 1) % uint64(len(l.accounts))
		l.bulkBytes, l.bulkPackets = 0, 0
	}
	return int(l.bulkAccount % uint64(len(l.accounts)))
}
