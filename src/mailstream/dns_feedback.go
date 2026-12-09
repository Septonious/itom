package mailstream

import (
	"encoding/binary"
	"errors"
	"time"
)

const (
	feedbackQueueSize = 24
	feedbackReceiptLimit = 32
	feedbackCompactMax = 96
	feedbackCopyLifetime = 100 * time.Millisecond
	feedbackFallbackDelay = 120 * time.Millisecond
	feedbackFreshness = 750 * time.Millisecond
)

// An authenticated DNS envelope contains exact logical records, not another
// reliable byte stream. A zero-length frame body confirms a received receipt.
type dnsFeedbackRecord struct {
	seq uint64
	plain []byte
}
type dnsFeedbackCopy struct {
	record dnsFeedbackRecord
	at time.Time
}
type dnsReceiptFallback struct {
	wire []byte
	deadline time.Time
}

// OPEN contains a user destination. DATA, physical mail proofs, startup and
// account negotiation stay on encrypted IMAP. Only metadata-only logical
// control frames are eligible for the authenticated plaintext service.
func dnsFeedbackEligible(kind byte) bool {
	switch kind {
	case frameReceipt, frameWindow, framePing, framePong, frameOpenOK, frameFIN, frameReset:
		return true
	}
	return false
}

func validDNSFeedback(f frame) bool {
	if !dnsFeedbackEligible(f.kind) {return false}
	switch f.kind {
	case frameOpenOK,frameFIN,frameReset,framePing,framePong:
		return len(f.data)==0
	default:
		return true
	}
}

// A record is one byte length, canonical varint sequence, and the original
// compact frame plaintext. The envelope MAC covers the entire batch and
// session binding. There are no inner tags or per-frame session headers.
func appendDNSFeedback(dst []byte,r dnsFeedbackRecord,limit int) ([]byte,bool) {
	if r.seq==0 {return dst,false}
	n:=binary.AppendUvarint(nil,r.seq)
	size:=len(n)+len(r.plain)
	if size>255 || len(dst)+1+size>limit {return dst,false}
	dst=append(dst,byte(size))
	dst=append(dst,n...)
	return append(dst,r.plain...),true
}

func decodeDNSFeedback(body []byte) ([]dnsFeedbackRecord,error) {
	if len(body)>feedbackCompactMax {return nil,ErrCapacity}
	var out []dnsFeedbackRecord
	for len(body)>0 {
		n:=int(body[0])
		body=body[1:]
		if n==0 || n>len(body) || len(out)>=feedbackQueueSize {return nil,ErrProtocol}
		seq,plain,ok:=takeVarint(body[:n])
		if !ok || seq==0 {return nil,ErrProtocol}
		if len(plain)>0 {
			f,err:=decodeFrame(plain)
			if err!=nil || !validDNSFeedback(f) {return nil,ErrProtocol}
		}
		out=append(out,dnsFeedbackRecord{seq:seq,plain:append([]byte(nil),plain...)})
		body=body[n:]
	}
	return out,nil
}

func (s *Session) noteDNSFeedback() {
	s.feedbackSeen.Store(time.Now().UnixNano())
	s.feedbackEnabled.Store(true)
}
func (s *Session) signalDNSFeedback() {
	s.feedbackActivity.Store(time.Now().UnixNano())
	select {case s.feedbackWake<-struct{}{}:default:}
}
func (s *Session) dnsFeedbackActive() bool {
	return time.Since(time.Unix(0,s.feedbackActivity.Load()))<time.Second
}
func (s *Session) dnsFeedbackFresh() bool {
	return s.feedbackEnabled.Load() && s.ctx.Err()==nil &&
		time.Since(time.Unix(0,s.feedbackSeen.Load()))<=feedbackFreshness
}

func (s *Session) offerDNSFeedback(kind byte,seq uint64,plain,wire []byte) bool {
	if !s.dnsFeedbackFresh() || !dnsFeedbackEligible(kind) {return false}
	f,err:=decodeFrame(plain)
	if err!=nil || f.kind!=kind || !validDNSFeedback(f) {return false}
	r:=dnsFeedbackRecord{seq:seq,plain:plain}
	limit:=int(s.feedbackLimit.Load())
	if _,ok:=appendDNSFeedback(nil,r,limit);!ok {s.feedbackDropped.Add(1);return false}
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if len(s.feedbackQueue)>=feedbackQueueSize ||
		kind==frameReceipt && len(s.feedbackReceipts)>=feedbackReceiptLimit {
		s.feedbackDropped.Add(1)
		return false
	}
	now:=time.Now()
	if kind==frameReceipt {
		s.feedbackReceipts[seq]=dnsReceiptFallback{wire:wire,deadline:now.Add(feedbackFallbackDelay)}
	}
	s.feedbackQueue=append(s.feedbackQueue,dnsFeedbackCopy{record:r,at:now})
	s.feedbackOffered.Add(1)
	s.signalDNSFeedback()
	return true
}

// Delivery confirmation is only for receipts (which have no ordinary ITOM
// receipt of their own). Losing a confirmation triggers ordinary mail fallback.
func (s *Session) confirmDNSReceipt(seq uint64) {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if _,ok:=s.feedbackReceipts[seq];ok {
		delete(s.feedbackReceipts,seq)
		s.feedbackConfirmed.Add(1)
		s.feedbackMailAvoided.Add(1)
	}
}

func (s *Session) queueDNSReceiptConfirmation(seq uint64) {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if len(s.feedbackConfirmations)>=feedbackReceiptLimit {return}
	s.feedbackConfirmations=append(s.feedbackConfirmations,dnsFeedbackCopy{
		record:dnsFeedbackRecord{seq:seq},at:time.Now()})
	s.signalDNSFeedback()
}

// Pack confirmations first, then already-admitted feedback. Expired and
// oversized items are never fragmented; logical mail fallback owns recovery.
func (s *Session) takeDNSFeedback(limit int) []byte {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	now:=time.Now()
	var out []byte
	count:=0
	pack:=func(queue []dnsFeedbackCopy) []dnsFeedbackCopy {
		keep:=queue[:0]
		for _,c:=range queue {
			if now.Sub(c.at)>feedbackCopyLifetime {
				s.feedbackDropped.Add(1)
				continue
			}
			if _,ok:=appendDNSFeedback(nil,c.record,limit);!ok {
				s.feedbackDropped.Add(1)
				continue
			}
			if next,ok:=appendDNSFeedback(out,c.record,limit);ok && count<feedbackQueueSize {
				out=next
				count++
			} else {keep=append(keep,c)}
		}
		clear(queue[len(keep):])
		return keep
	}
	s.feedbackConfirmations=pack(s.feedbackConfirmations)
	s.feedbackQueue=pack(s.feedbackQueue)
	if len(out)>0 {s.feedbackActivity.Store(now.UnixNano())}
	return out
}

// Only the already MAC-verified, UID/session-bound exchange service calls
// this method. Validate every member before queuing the batch for the one
// logical receive owner. Never feed unencrypted records into the mail reader.
func (s *Session) acceptDNSFeedback(body []byte) error {
	if len(body)==0 {return nil}
	records,err:=decodeDNSFeedback(body)
	if err!=nil {return err}
	if s.ctx.Err()!=nil {return ErrClosed}
	select {
	case s.feedbackInput<-records:
		s.feedbackReceived.Add(uint64(len(records)))
		s.signalDNSFeedback()
		return nil
	default:
		s.feedbackDropped.Add(uint64(len(records)))
		return ErrCapacity
	}
}

// The ordinary receipt owner services these bounded fallback obligations.
// No secondary stream ARQ or goroutine waits on an individual DNS record.
func (s *Session) flushDNSReceiptFallbacks(mail func([]byte)error) error {
	for range 4 {
		s.feedbackMu.Lock()
		now:=time.Now()
		var seq uint64
		var candidate dnsReceiptFallback
		for id,p:=range s.feedbackReceipts {
			if !now.Before(p.deadline) {
				seq,candidate=id,p
				break
			}
		}
		s.feedbackMu.Unlock()
		if seq==0 {return nil}
		if err:=mail(candidate.wire);err!=nil {
			if errors.Is(err,ErrCapacity) {return nil}
			return err
		}
		s.feedbackMu.Lock()
		delete(s.feedbackReceipts,seq)
		s.feedbackMu.Unlock()
		s.feedbackFallback.Add(1)
	}
	return nil
}

type DNSFeedbackStats struct {
	Offered uint64 `json:"offered"`
	Received uint64 `json:"received"`
	Dropped uint64 `json:"dropped"`
	Confirmed uint64 `json:"confirmed"`
	MailFallback uint64 `json:"mail_fallback"`
	MailAvoided uint64 `json:"mail_avoided"`
}
func (s *Session) DNSFeedbackStats() DNSFeedbackStats {
	return DNSFeedbackStats{Offered:s.feedbackOffered.Load(),Received:s.feedbackReceived.Load(),
		Dropped:s.feedbackDropped.Load(),Confirmed:s.feedbackConfirmed.Load(),MailFallback:s.feedbackFallback.Load(),MailAvoided:s.feedbackMailAvoided.Load()}
}
