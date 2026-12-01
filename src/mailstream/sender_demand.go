package mailstream

import (
	"encoding/binary"
	"time"
)

// An authenticated client report describes its own upload pressure. This is not
// a capacity estimate: the ingress must independently observe receive progress
// and healthy paths before it can widen a grant. No extra mailbox publication
// is needed; the report rides on the existing client heartbeat.
const senderDemandSize = 33

type SenderDemand struct {
	Sequence  uint64 `json:"sequence"`
	Delivered uint64 `json:"delivered_wire_bytes"`
	Retries   uint64 `json:"retransmitted_bulk_wire_bytes"`
	Unsent    uint64 `json:"unsent_wire_bytes"`
	Queued    uint64 `json:"queued_mime_bytes"`
}

func (d SenderDemand) encode() []byte {
	b := make([]byte, 1, senderDemandSize)
	b[0] = 1
	b = binary.BigEndian.AppendUint64(b, d.Delivered)
	b = binary.BigEndian.AppendUint64(b, d.Retries)
	b = binary.BigEndian.AppendUint64(b, d.Unsent)
	return binary.BigEndian.AppendUint64(b, d.Queued)
}

func decodeSenderDemand(token uint64, b []byte) (SenderDemand, error) {
	if len(b) != senderDemandSize || b[0] != 1 || token&bearerSeqMask == 0 {
		return SenderDemand{}, ErrProtocol
	}
	d := SenderDemand{Sequence: token & bearerSeqMask, Delivered: binary.BigEndian.Uint64(b[1:9]), Retries: binary.BigEndian.Uint64(b[9:17]), Unsent: binary.BigEndian.Uint64(b[17:25]), Queued: binary.BigEndian.Uint64(b[25:33])}
	if d.Unsent > maxPendingBytes || d.Queued > 20*uint64(maximumRetentionBudget) {
		return SenderDemand{}, ErrProtocol
	}
	return d, nil
}

func (s *Session) observeSenderDemand(token uint64, b []byte, now time.Time) error {
	d, err := decodeSenderDemand(token, b)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.Sequence <= s.peerUpload.Sequence {
		return nil
	}
	if d.Delivered < s.peerUpload.Delivered || d.Retries < s.peerUpload.Retries {
		return ErrProtocol
	}
	s.peerUpload, s.peerUploadAt = d, now
	return nil
}

// Called with Session.mu held. The mailbox counters are sampled separately
// to avoid lock inversion between the session and IMAP owners.
func (s *Session) senderDemandLocked() SenderDemand {
	d := SenderDemand{Delivered: s.delivery.totalDelivered, Retries: s.retransmittedBulkBytes}
	for _, p := range s.pending {
		if p.kind == frameData && !p.priority && p.attempts == 0 {
			d.Unsent += uint64(len(p.wire))
		}
	}
	return d
}

func (l *IMAPLink) queuedUploadMIME(id SessionID) uint64 {
	var bytes uint64
	for _, a := range l.accounts {
		a.mu.Lock()
		if a.id == id && a.ready && !a.failed && !a.parking.Load() && len(a.bulk) > 0 {
			bytes += uint64(max(0, a.queuedBytes))
		}
		a.mu.Unlock()
	}
	return bytes
}
