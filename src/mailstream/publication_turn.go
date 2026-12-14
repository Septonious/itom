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
		l.advanceBulkTurn()
	}
	return int(l.bulkAccount % uint64(len(l.accounts)))
}

// Called under l.mu. Only the next scheduling choice changes.
func (l *IMAPLink) advanceBulkTurn() {
	l.bulkAccount = (l.bulkAccount + 1) % uint64(len(l.accounts))
	l.bulkBytes, l.bulkPackets = 0, 0
}

// A full paced quantum ends even when the next timer gap will be under
// eight ms. Never let a deferral skip an unused account or restart discovery.
func (l *IMAPLink) closePacedTurn(id SessionID) {
	if !l.adaptiveAccounts.Load() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.attached == id && l.bulkStartupBytes <= 0 && l.bulkPackets > 0 {
		l.advanceBulkTurn()
	}
}

// The routing turn moves on once another same-sized sealed packet will
// not fit. Drain anything already queued, but never start an extra 2–8 ms
// wait for the next turn on a nearly full DATA message. Mixed small
// records can still use the remaining space without waiting.
func waitForBulkFill(used, last, limit int) bool {
	return used+min(last+4, 4096) <= limit
}

// RC15 showed 400+ ms DATA tails on individual writers even with a
// fast CONTROL path. Keep this evidence on the physical DATA pipe.
// A late completion cannot delay a replacement connection.
func (p *mailPipe) observeDataAppend(start, end time.Time) {
	if end.Sub(start) >= 200*time.Millisecond {
		p.dataSlowAt.Store(end.UnixNano())
	}
}

// Called with one publication outstanding. Always allow an idle writer
// to take a new turn. The most recent start is a conservative lower bound
// when two overlapping commands have completed out of order.
func (p *mailPipe) delayedData(now time.Time) bool {
	if start := p.dataStarted.Load(); start > 0 && now.UnixNano()-start >= int64(150*time.Millisecond) {
		return true
	}
	at := p.dataSlowAt.Load()
	return at > 0 && rc35Fresh(time.Unix(0, at), now, 2*time.Second)
}
