package mailstream

import "time"

// Session.mu serializes sequence allocation, insertion and removal. Within
// each class, insertion order is therefore already wire sequence order.
// The pending map remains authoritative for receipts and final revalidation.
type dispatchOrder [6]struct {
	head, tail *pendingPacket
}

func dispatchClass(p *pendingPacket) int {
	band := 4
	switch {
	case storageControl(p.kind):
		band = 0
	case negotiationControl(p.kind):
		band = 2
	}
	if !p.priority {
		band++
	}
	return band
}

func (q *dispatchOrder) add(seq uint64, p *pendingPacket) {
	b := &q[dispatchClass(p)]
	p.sequence, p.prev = seq, b.tail
	if b.tail == nil {
		b.head = p
	} else {
		b.tail.next = p
	}
	b.tail = p
}

func (q *dispatchOrder) remove(p *pendingPacket) {
	b := &q[dispatchClass(p)]
	if p.prev == nil {
		b.head = p.next
	} else {
		p.prev.next = p.next
	}
	if p.next == nil {
		b.tail = p.prev
	} else {
		p.next.prev = p.prev
	}
	p.prev, p.next = nil, nil
}

// Snapshot under the session lock. Only the dispatcher changes sent and
// attempts. A removed packet can still be in the snapshot, so dispatch
// rechecks the exact packet pointer before consulting the link.
func (s *Session) dueLocked(dst []*pendingPacket, now time.Time, rto time.Duration) []*pendingPacket {
	for i := range s.order {
		for p := s.order[i].head; p != nil; p = p.next {
			if p.dnsFirst {
				if s.dnsFeedbackFresh() && now.Before(p.dnsDeadline) {
					continue
				}
			} else if !p.sent.IsZero() {
				age := now.Sub(p.sent)
				// Every retry has at least min(rto, 1s) of backoff.
				if age < min(rto, time.Second) || age < retryAfter(p, rto) {
					continue
				}
			}
			dst = append(dst, p)
		}
	}
	return dst
}
