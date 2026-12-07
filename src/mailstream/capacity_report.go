package mailstream

import (
	"encoding/binary"
	"time"
)

// CapacityReport is an authenticated advisory observation, never a grant.
// Local receipt time bounds freshness without comparing endpoint clocks.
// QualityAtMS is only an identity within the reporting endpoint's epoch.
type CapacityReport struct {
	Sequence                                                   uint64
	ReceivedAtMS                                               int64
	Demand, Progress, Healthy, Congested, Fresh, Quiet, Severe bool
	Ready, BaselineSamples                                     int
	Rate, Queue                                                int64
	Epoch                                                      uint32
	QualityAtMS, AppRTT, CommandP95, PublicationP95, ExcessMS  int64
}

const capacityReportSize = 36

func encodeCapacityReport(r CapacityReport) []byte {
	b := make([]byte, capacityReportSize)
	b[0] = 2
	b[1] = byte(r.Ready)
	for i, v := range []bool{r.Demand, r.Progress, r.Healthy, r.Congested, r.Fresh, r.Quiet, r.Severe} {
		if v {
			b[2] |= 1 << i
		}
	}
	binary.BigEndian.PutUint32(b[3:7], r.Epoch)
	binary.BigEndian.PutUint64(b[7:15], uint64(min(r.Rate, 1<<30)))
	binary.BigEndian.PutUint32(b[15:19], uint32(min(r.Queue, 1<<28)))
	b[19] = byte(min(64, max(0, r.BaselineSamples)))
	binary.BigEndian.PutUint64(b[20:28], uint64(max(0, r.QualityAtMS)))
	for i, v := range []int64{r.AppRTT, r.CommandP95, r.PublicationP95, r.ExcessMS} {
		binary.BigEndian.PutUint16(b[28+2*i:30+2*i], uint16(min(65535, max(0, v))))
	}
	return b
}

func decodeCapacityReport(b []byte, seq uint64, now time.Time) (*CapacityReport, error) {
	if seq == 0 || len(b) != capacityReportSize || b[0] != 2 || b[1] > 20 || b[2]&0x80 != 0 || b[19] > 64 {
		return nil, ErrProtocol
	}
	rate := binary.BigEndian.Uint64(b[7:15])
	queue := binary.BigEndian.Uint32(b[15:19])
	q := binary.BigEndian.Uint64(b[20:28])
	if rate > 1<<30 || queue > 1<<28 || q > 1<<63-1 {
		return nil, ErrProtocol
	}
	v := b[2]
	return &CapacityReport{Sequence: seq, ReceivedAtMS: now.UnixMilli(), Ready: int(b[1]), Demand: v&1 != 0, Progress: v&2 != 0, Healthy: v&4 != 0, Congested: v&8 != 0, Fresh: v&16 != 0, Quiet: v&32 != 0, Severe: v&64 != 0, Epoch: binary.BigEndian.Uint32(b[3:7]), Rate: int64(rate), Queue: int64(queue), BaselineSamples: int(b[19]), QualityAtMS: int64(q), AppRTT: int64(binary.BigEndian.Uint16(b[28:30])), CommandP95: int64(binary.BigEndian.Uint16(b[30:32])), PublicationP95: int64(binary.BigEndian.Uint16(b[32:34])), ExcessMS: int64(binary.BigEndian.Uint16(b[34:36]))}, nil
}

func (s *Session) ReportCapacity(r CapacityReport) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || !l.adaptiveAccounts.Load() || s.server || r.Ready < 0 || r.Ready > 20 || r.Rate < 0 || r.Queue < 0 {
		return ErrProtocol
	}
	return s.trySend(frame{kind: frameCapacityReport, offset: s.capacitySequence.Add(1), data: encodeCapacityReport(r)}, true)
}
func (s *Session) applyCapacityReport(f frame) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || !l.adaptiveAccounts.Load() || !s.server || f.stream != 0 {
		return ErrProtocol
	}
	r, err := decodeCapacityReport(f.data, f.offset, time.Now())
	if err != nil {
		return err
	}
	// The receive loop is the only writer. Late retransmits cannot refresh TTL.
	if old := s.peerCapacity.Load(); old == nil || r.Sequence > old.Sequence {
		s.peerCapacity.Store(r)
	}
	return nil
}

// Return the last observation even if expired, for diagnostic attribution.
// Callers MUST check validity before using it as current evidence.
func (s *Session) PeerCapacity(now time.Time) (CapacityReport, bool) {
	r := s.peerCapacity.Load()
	if r == nil {
		return CapacityReport{}, false
	}
	age := now.UnixMilli() - r.ReceivedAtMS
	return *r, age >= 0 && age <= 3500
}

// NegotiatedAccountCeiling is the authenticated accepted maximum, not the current grant.
func (s *Session) NegotiatedAccountCeiling() int {
	if l, ok := s.link.(*IMAPLink); ok {
		return int(l.accountCeiling.Load())
	}
	return 0
}
