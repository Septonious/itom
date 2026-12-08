package mailstream

import (
	"bytes"
	"encoding/binary"
	"time"
)

const (
	peerDNSCapacityTTL    = 2 * time.Second
	peerDNSReportInterval = 500 * time.Millisecond
)

func sessionAuxiliary(link Link) Auxiliary {
	switch l := link.(type) {
	case *IMAPLink:
		return l.auxiliary.get()
	case *AuxiliaryLink:
		return l.Carrier
	default:
		return nil
	}
}

// A client reports its downstream estimate, which is the authority's outgoing
// capacity. Never treat this advisory as a physical IMAP path proof or a grant.
// A lost report expires locally; no synchronized clocks are required.
func encodeDNSCapacity(s AuxiliaryStatus) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint32(b, uint32(min(auxCapacityLimitBPS, max(0, s.RXCapacityBPS))))
	binary.BigEndian.PutUint16(b[4:], uint16(min(65535, max(0, s.RTTMillis))))
	b[6] = byte(min(100, max(0, s.Healthy)))
	b[7] = byte(min(100, max(0, s.Total)))
	return b
}

func decodeDNSCapacity(b []byte) (AuxiliaryStatus, bool) {
	if len(b) != 8 {
		return AuxiliaryStatus{}, false
	}
	s := AuxiliaryStatus{Configured: true, State: "degraded", CapacityBPS: int64(binary.BigEndian.Uint32(b)), RTTMillis: int64(binary.BigEndian.Uint16(b[4:])), Healthy: int(b[6]), Total: int(b[7])}
	if s.CapacityBPS > auxCapacityLimitBPS || s.Total < 1 || s.Total > 100 || s.Healthy > s.Total || s.Healthy == 0 && s.CapacityBPS != 0 {
		return AuxiliaryStatus{}, false
	}
	if s.Healthy >= (s.Total+1)/2 && s.RTTMillis > 0 && s.RTTMillis < 200 {
		s.State = "ready"
	}
	return s, true
}

func (s *Session) reportDNSCapacity() {
	ticker := time.NewTicker(auxBudgetInterval)
	defer ticker.Stop()
	var last []byte
	var sent time.Time
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			a := sessionAuxiliary(s.link)
			if a == nil {
				return
			}
			q := a.Status()
			if q.State != "ready" && q.State != "degraded" || q.FeedbackQueued != 0 {
				continue
			}
			body := encodeDNSCapacity(q)
			// At most four tiny reports/sec; refresh unchanged observations
			// every half second. Do not retain obsolete reports for retry.
			if bytes.Equal(body, last) && now.Sub(sent) < peerDNSReportInterval {
				continue
			}
			plain, e := (frame{kind: frameDNSCapacity, data: body}).encode()
			if e != nil {
				continue
			}
			wire, _, e := s.cipher.seal(plain)
			if e == nil && a.TrySend(s.ctx, wire, AuxiliaryFeedback) == nil {
				last, sent = body, now
			}
		}
	}
}

func (s *Session) acceptDNSCapacity(f frame, seq uint64) {
	if !s.server || f.stream != 0 || f.offset != 0 {
		return
	}
	q, ok := decodeDNSCapacity(f.data)
	if !ok {
		return
	}
	if a, ok := sessionAuxiliary(s.link).(interface {
		acceptPeerCapacity(SessionID, uint64, AuxiliaryStatus, time.Time)
	}); ok {
		a.acceptPeerCapacity(s.cipher.id, seq, q, time.Now())
	}
}

func (p *PacketLanes) beginPeerSession(id SessionID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.requirePeerCapacity {
		return
	}
	p.peerSession = id
	p.peerSequence, p.peerSeen = 0, false
	p.peerAt = time.Time{}
	p.status.CapacityBPS = 0
	p.budget = auxiliaryBudget{}
}

func (p *PacketLanes) acceptPeerCapacity(id SessionID, seq uint64, s AuxiliaryStatus, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.requirePeerCapacity || p.closed || id != p.peerSession || id == (SessionID{}) || p.peerSeen && seq <= p.peerSequence || s.Total != p.status.Total {
		return
	}
	// Expired capacity cannot earn tokens while a fresh report is absent.
	p.refreshBudgetLocked(now)
	p.peerSequence, p.peerSeen, p.peerAt = seq, true, now
	s.Configured = true
	p.status = s
	p.refreshBudgetLocked(now)
}
