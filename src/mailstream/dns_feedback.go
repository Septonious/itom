package mailstream

import (
	"encoding/binary"
	"time"
)

const feedbackCopyQueueSize = 4
const feedbackCopyLifetime = 150 * time.Millisecond
const feedbackFreshness = 750 * time.Millisecond
const feedbackCompactMax = 96

type dnsFeedbackCopy struct {
	record []byte
	at time.Time
}

// Logical feedback only. Never route application DATA, account measurements,
// negotiation, storage maintenance or handshake records to the diagnostic path.
func dnsFeedbackEligible(kind byte) bool {
	switch kind {
	case frameReceipt, frameWindow, framePing, framePong:
		return true
	}
	return false
}

// The outer authenticated session is supplied once per exchange. Recover the
// identical original header before verifying the unchanged Noise tag.
func compactFeedback(id SessionID, wire []byte) ([]byte,error) {
	kind, sid, seq, err := parseHeader(wire)
	if err != nil || kind != sealed || sid != id || seq == 0 || len(wire) <= headerSize+16 {
		return nil,ErrProtocol
	}
	out := binary.AppendUvarint(nil,seq)
	out = append(out,wire[headerSize:]...)
	if len(out) > feedbackCompactMax {
		return nil,ErrCapacity
	}
	return out,nil
}

func restoreFeedback(id SessionID, record []byte) ([]byte,error) {
	seq, rest, ok := takeVarint(record)
	if !ok || seq == 0 || len(rest) <= 16 || len(record) > feedbackCompactMax {
		return nil,ErrProtocol
	}
	return append(header(sealed,id,seq),rest...),nil
}

// These copies have no delivery authority and never block the IMAP scheduler.
// A lost or expired copy is harmless because the original was admitted to mail.
func (s *Session) noteDNSFeedback() {
	s.feedbackSeen.Store(time.Now().UnixNano())
	s.feedbackEnabled.Store(true)
}

func (s *Session) offerDNSFeedback(kind byte, wire []byte) {
	if !s.feedbackEnabled.Load() || !dnsFeedbackEligible(kind) || s.ctx.Err() != nil {
		return
	}
	if time.Since(time.Unix(0,s.feedbackSeen.Load()))>feedbackFreshness || len(s.feedbackCopies)==cap(s.feedbackCopies) {
		s.feedbackDropped.Add(1)
		return
	}
	record, err := compactFeedback(s.cipher.id,wire)
	if err != nil {
		s.feedbackDropped.Add(1)
		return
	}
	select {
	case s.feedbackCopies <- dnsFeedbackCopy{record:record,at:time.Now()}:
		s.feedbackOffered.Add(1)
	default:
		s.feedbackDropped.Add(1)
	}
}

func (s *Session) takeDNSFeedback(limit int) []byte {
	for {
		select {
		case copy := <-s.feedbackCopies:
			if time.Since(copy.at) <= feedbackCopyLifetime && len(copy.record) <= limit {
				return copy.record
			}
			s.feedbackDropped.Add(1)
		default:
			return nil
		}
	}
}

// Validate the original Noise ciphertext and allowlisted logical kind before
// entering the normal receive owner. It remains responsible for deduplication
// and receipt processing. No physical mail proof is inferred.
func (s *Session) acceptDNSFeedback(record []byte) error {
	if len(record)==0 {
		return nil
	}
	wire,err := restoreFeedback(s.cipher.id,record)
	if err != nil {
		return err
	}
	plain,_,err := s.cipher.open(wire)
	if err != nil {
		return err
	}
	f,err := decodeFrame(plain)
	if err != nil || !dnsFeedbackEligible(f.kind) {
		return ErrProtocol
	}
	if s.ctx.Err()!=nil {
		return ErrClosed
	}
	select {
	case s.input <- wire:
		s.feedbackReceived.Add(1)
		return nil
	default:
		s.feedbackDropped.Add(1)
		return ErrCapacity
	}
}

type DNSFeedbackStats struct {
	Offered uint64 `json:"offered"`
	Received uint64 `json:"received"`
	Dropped uint64 `json:"dropped"`
}
func (s *Session) DNSFeedbackStats() DNSFeedbackStats {
	return DNSFeedbackStats{Offered:s.feedbackOffered.Load(),Received:s.feedbackReceived.Load(),Dropped:s.feedbackDropped.Load()}
}
