package mailstream

import "time"

// ApplicationProgress is a bounded session-local view. It only counts real
// application work, independently of trace collection, probes and control IO.
// Age is monotonic. Before the first receipt, measure from first demand.
type ApplicationProgress struct {
	Streams         int
	PendingPackets  int
	OldestPendingMS int64
	AckedPackets    uint64
	PayloadBytes    uint64
	AckAgeMS        int64
	PayloadAgeMS    int64
}

type applicationProgress struct {
	first, ack, payload time.Time
	acked, bytes        uint64
}

func internalTarget(target string) bool {
	switch target {
	case mailLatencyProbeTarget, "path.mailstream.itom.invalid:1", "path.mailstream.itom.invalid:2", "itom-admin.internal:1":
		return true
	}
	return false
}

// All pending inserts and removals run under Session.mu. Preserve the
// original enqueue time through publication retries and duplicate receipts.
func (s *Session) addPendingLocked(seq uint64, p *pendingPacket, stream *Stream) {
	if p.priority && p.kind == frameData {
		s.interactivePending++
		s.interactiveBytes += len(p.wire)
	}
	if stream != nil && !stream.internal && (p.kind == frameData || p.kind == frameOpen) {
		p.appQueued = time.Now()
		if s.app.first.IsZero() {
			s.app.first = p.appQueued
		}
	}
	s.order.add(seq, p)
	s.pending[seq] = p
	s.pendingBytes += len(p.wire)
}

func (s *Session) removePendingLocked(seq uint64, p *pendingPacket, receipt bool) {
	if p.priority && p.kind == frameData {
		s.interactivePending--
		s.interactiveBytes -= len(p.wire)
	}
	if receipt && !p.appQueued.IsZero() && p.attempts > 0 {
		s.app.acked++
		s.app.ack = time.Now()
	}
	s.pendingBytes -= len(p.wire)
	s.order.remove(p)
	delete(s.pending, seq)
}

// Called after the stream has rejected duplicates and reserved receive
// credit. Like window updates, this takes the session lock after the stream.
func (s *Session) receivedApplication(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app.bytes += uint64(n)
	s.app.payload = time.Now()
	if s.app.first.IsZero() {
		s.app.first = s.app.payload
	}
}

// Observe once per UI snapshot. Walk the bounded pending set here instead
// of scanning it for every short DATA admission.
func (s *Session) ApplicationProgress() ApplicationProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	age := func(t time.Time) int64 {
		if t.IsZero() {
			t = s.app.first
		}
		if t.IsZero() {
			return 0
		}
		return max(0, now.Sub(t).Milliseconds())
	}
	out := ApplicationProgress{AckedPackets: s.app.acked, PayloadBytes: s.app.bytes,
		AckAgeMS: age(s.app.ack), PayloadAgeMS: age(s.app.payload)}
	for _, stream := range s.streams {
		if !stream.internal {
			out.Streams++
		}
	}
	for _, p := range s.pending {
		if !p.appQueued.IsZero() {
			out.PendingPackets++
			out.OldestPendingMS = max(out.OldestPendingMS, age(p.appQueued))
		}
	}
	return out
}

// Six 15 Hz flows fill 64 outstanding records in 711 ms, even at only
// 4.5 kB/s. A delayed receipt then blocks all six streams. Let tiny writes
// borrow up to 64 unused ordinary slots inside the ordinary pending limits.
// Keep the original encrypted-byte ceiling and the independent final reserve
// for RESET, WINDOW and reclamation. Caller holds Session.mu.
func (s *Session) interactiveRoomLocked(payload, wire int) bool {
	if s.interactivePending < controlReserve {
		return true
	}
	return s.delivery.adaptive && payload <= 256 && s.interactivePending < 2*controlReserve &&
		s.interactiveBytes+wire <= interactiveReserveBytes &&
		len(s.pending) < maxPendingPackets && s.pendingBytes+wire <= maxPendingBytes
}
