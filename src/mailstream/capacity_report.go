package mailstream

import (
	"encoding/binary"
	"time"
)

// CapacityReport is an authenticated advisory observation, never a grant.
// Local receipt time bounds freshness without comparing endpoint clocks.
type CapacityReport struct {
	Sequence                                           uint64
	ReceivedAtMS                                       int64
	Demand, Progress, Healthy, Congested, Fresh, Quiet bool
	Ready                                              int
	Rate, Queue                                        int64
	Epoch                                              uint32
}

func (s *Session) ReportCapacity(r CapacityReport) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || !l.adaptiveAccounts.Load() || s.server || r.Ready < 0 || r.Ready > 20 || r.Rate < 0 || r.Queue < 0 {
		return ErrProtocol
	}
	b := make([]byte, 22)
	b[0] = 1
	b[1] = byte(r.Ready)
	for i, v := range []bool{r.Demand, r.Progress, r.Healthy, r.Congested, r.Fresh, r.Quiet} {
		if v {
			b[2] |= 1 << i
		}
	}
	binary.BigEndian.PutUint32(b[3:7], r.Epoch)
	binary.BigEndian.PutUint64(b[7:15], uint64(min(r.Rate, 1<<30)))
	// Queue is bounded by the current sender/receiver protocol limits.
	binary.BigEndian.PutUint32(b[15:19], uint32(min(r.Queue, 1<<28)))
	return s.trySend(frame{kind: frameCapacityReport, offset: s.capacitySequence.Add(1), data: b}, true)
}
func (s *Session) applyCapacityReport(f frame) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || !l.adaptiveAccounts.Load() || !s.server || f.stream != 0 || f.offset == 0 || len(f.data) != 22 || f.data[0] != 1 || f.data[1] > 20 || f.data[2]&0xc0 != 0 || f.data[19] != 0 || f.data[20] != 0 || f.data[21] != 0 {
		return ErrProtocol
	}
	rate := binary.BigEndian.Uint64(f.data[7:15])
	queue := binary.BigEndian.Uint32(f.data[15:19])
	if rate > 1<<30 || queue > 1<<28 {
		return ErrProtocol
	}
	v := f.data[2]
	r := &CapacityReport{Sequence: f.offset, ReceivedAtMS: time.Now().UnixMilli(), Ready: int(f.data[1]), Demand: v&1 != 0, Progress: v&2 != 0, Healthy: v&4 != 0, Congested: v&8 != 0, Fresh: v&16 != 0, Quiet: v&32 != 0, Epoch: binary.BigEndian.Uint32(f.data[3:7]), Rate: int64(rate), Queue: int64(queue)}
	// The receive loop is the only writer. Late retransmits cannot refresh TTL.
	if old := s.peerCapacity.Load(); old == nil || r.Sequence > old.Sequence {
		s.peerCapacity.Store(r)
	}
	return nil
}
func (s *Session) PeerCapacity(now time.Time) (CapacityReport, bool) {
	r := s.peerCapacity.Load()
	if r == nil || now.UnixMilli()-r.ReceivedAtMS > 3500 || now.UnixMilli() < r.ReceivedAtMS {
		return CapacityReport{}, false
	}
	return *r, true
}

// NegotiatedAccountCeiling is the authenticated accepted maximum, not the current grant.
func (s *Session) NegotiatedAccountCeiling() int {
	if l, ok := s.link.(*IMAPLink); ok {
		return int(l.accountCeiling.Load())
	}
	return 0
}
