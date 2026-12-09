package mailstream

import (
	"encoding/binary"
	"errors"
	"math/bits"
	"time"
)

const (
	feedbackQueueSize = 24
	feedbackReceiptLimit = 32
	feedbackCompactMax = 96
	feedbackCopyLifetime = 100 * time.Millisecond
	feedbackMaxLease = 240 * time.Millisecond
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
	deadline time.Time
}
type dnsReceiptFallback struct {
	wire []byte
	deadline time.Time
	publishing bool
	confirmed bool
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
func feedbackEncodedSize(r dnsFeedbackRecord) int {
	if r.seq==0 {return 0}
	size:=(bits.Len64(r.seq)+6)/7+len(r.plain)
	if size>255 {return 0}
	return size+1
}

func appendDNSFeedback(dst []byte,r dnsFeedbackRecord,limit int) ([]byte,bool) {
	size:=feedbackEncodedSize(r)
	if size==0 || len(dst)+size>limit {return dst,false}
	var n [10]byte
	length:=binary.PutUvarint(n[:],r.seq)
	dst=append(dst,byte(size-1))
	dst=append(dst,n[:length]...)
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
	return s.feedbackEnabled.Load() && s.feedbackLeaseMS.Load()>=0 && s.ctx.Err()==nil &&
		time.Since(time.Unix(0,s.feedbackSeen.Load()))<=feedbackFreshness
}

// Eligibility is based on one useful delivery opportunity, not on both
// delivery and its subsequent confirmation. A late/missing confirmation
// still triggers bounded, idempotent mail fallback. The confirmation lease
// remains capped independently of admission.
func feedbackLeaseForRate(qps int, wireRTT time.Duration) time.Duration {
	if qps<=0 || wireRTT<=0 {return 0}
	opportunity:=max(time.Second/time.Duration(qps),wireRTT)+wireRTT+20*time.Millisecond
	if opportunity>feedbackMaxLease {return 0}
	confirmation:=2*(opportunity-20*time.Millisecond)+20*time.Millisecond
	return min(feedbackMaxLease,max(feedbackFallbackDelay,confirmation))
}

func (s *Session) dnsFeedbackLease(kind byte) time.Duration {
	ms:=s.feedbackLeaseMS.Load()
	if ms<0 {return 0}
	lease:=feedbackFallbackDelay
	if ms>0 {lease=time.Duration(ms)*time.Millisecond}
	// Do not reject an entire low-latency path just because a second
	// confirmation exchange might be slow. Bound speculative ping delay.
	if kind==framePing || kind==framePong {lease=min(lease,200*time.Millisecond)}
	return lease
}

func (s *Session) cancelDNSFeedback(seq uint64) {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	s.removeDNSFeedbackLocked(seq)
}

func (s *Session) removeDNSFeedbackLocked(seq uint64) {
	keep:=s.feedbackQueue[:0]
	for _,c:=range s.feedbackQueue {if c.record.seq!=seq {keep=append(keep,c)}}
	clear(s.feedbackQueue[len(keep):])
	s.feedbackQueue=keep
}

func (s *Session) offerDNSFeedback(kind byte,seq uint64,plain,wire []byte) bool {
	return s.offerDNSFeedbackLease(kind,seq,plain,wire)>0
}
func (s *Session) offerDNSFeedbackLease(kind byte,seq uint64,plain,wire []byte) time.Duration {
	if !dnsFeedbackEligible(kind) {return 0}
	if !s.dnsFeedbackFresh() {
		if s.feedbackSeen.Load()!=0 {s.feedbackBypassed.Add(1)}
		return 0
	}
	lease:=s.dnsFeedbackLease(kind)
	if lease<=0 {s.feedbackBypassed.Add(1);return 0}
	f,err:=decodeFrame(plain)
	if err!=nil || f.kind!=kind || !validDNSFeedback(f) {return 0}
	r:=dnsFeedbackRecord{seq:seq,plain:plain}
	limit:=int(s.feedbackLimit.Load())
	size:=feedbackEncodedSize(r)
	if size==0 || size>limit {s.feedbackDropped.Add(1);return 0}
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if len(s.feedbackQueue)>=feedbackQueueSize ||
		kind==frameReceipt && len(s.feedbackReceipts)>=feedbackReceiptLimit {
		s.feedbackDropped.Add(1)
		return 0
	}
	// Expired copies have no delivery authority; fallback obligations remain.
	now:=time.Now()
	prune:=func(queue []dnsFeedbackCopy) []dnsFeedbackCopy {
		keep:=queue[:0]
		for _,q:=range queue {
			if !q.deadline.IsZero() && !now.Before(q.deadline) {s.feedbackExpired.Add(1);s.feedbackDropped.Add(1)} else {keep=append(keep,q)}
		}
		clear(queue[len(keep):]);return keep
	}
	s.feedbackConfirmations=prune(s.feedbackConfirmations)
	s.feedbackQueue=prune(s.feedbackQueue)
	// Only admit work that fits the next bounded batch. No queue debt.
	planned:=size
	for _,queue:=range [][]dnsFeedbackCopy{s.feedbackConfirmations,s.feedbackQueue} {
		for _,q:=range queue {
			n:=feedbackEncodedSize(q.record)
			if n==0 {s.feedbackBypassed.Add(1);return 0}
			planned+=n
		}
	}
	if len(s.feedbackConfirmations)+len(s.feedbackQueue)>=feedbackQueueSize || planned>limit {s.feedbackBypassed.Add(1);return 0}
	if kind==frameReceipt && !s.feedbackParallel.Load() {
		s.feedbackReceipts[seq]=dnsReceiptFallback{wire:wire,deadline:now.Add(lease)}
	}
	s.feedbackQueue=append(s.feedbackQueue,dnsFeedbackCopy{record:r,at:now,deadline:now.Add(lease)})
	s.feedbackOffered.Add(1)
	if s.feedbackParallel.Load(){s.feedbackParallelOffered.Add(1)}
	s.signalDNSFeedback()
	return lease
}

// Delivery confirmation is only for receipts (which have no ordinary ITOM
// receipt of their own). Losing a confirmation triggers ordinary mail fallback.
func (s *Session) confirmDNSReceipt(seq uint64) {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if p,ok:=s.feedbackReceipts[seq];ok {
		if p.publishing {p.confirmed=true;s.feedbackReceipts[seq]=p;return}
		delete(s.feedbackReceipts,seq)
		s.removeDNSFeedbackLocked(seq)
		s.feedbackConfirmed.Add(1)
		s.feedbackMailAvoided.Add(1)
	}
}

func (s *Session) queueDNSReceiptConfirmation(seq uint64) {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if len(s.feedbackConfirmations)>=feedbackReceiptLimit {return}
	s.feedbackConfirmations=append(s.feedbackConfirmations,dnsFeedbackCopy{
		record:dnsFeedbackRecord{seq:seq},at:time.Now(),deadline:time.Now().Add(feedbackMaxLease)})
	s.signalDNSFeedback()
}

// Pack confirmations first, then already-admitted feedback. Expired and
// oversized items are never fragmented; logical mail fallback owns recovery.
func (s *Session) takeDNSFeedback(limit int) []byte {
	s.feedbackMu.Lock()
	defer s.feedbackMu.Unlock()
	if len(s.feedbackConfirmations)==0 && len(s.feedbackQueue)==0 {return nil}
	now:=time.Now()
	var storage [feedbackCompactMax]byte
	out:=storage[:0]
	limit=min(limit,len(storage))
	count:=0
	pack:=func(queue []dnsFeedbackCopy) []dnsFeedbackCopy {
		keep:=queue[:0]
		for _,c:=range queue {
			if !c.deadline.IsZero() && !now.Before(c.deadline) || c.deadline.IsZero() && now.Sub(c.at)>feedbackCopyLifetime {
				s.feedbackExpired.Add(1)
				s.feedbackDropped.Add(1)
				continue
			}
			if size:=feedbackEncodedSize(c.record);size==0 || size>limit {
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
	if s.feedbackLeaseMS.Load()<0 {
		s.feedbackDropped.Add(uint64(len(s.feedbackQueue)))
		clear(s.feedbackQueue);s.feedbackQueue=s.feedbackQueue[:0]
	} else {s.feedbackQueue=pack(s.feedbackQueue)}
	if len(out)>0 {s.feedbackActivity.Store(now.UnixNano())}
	// The returned batch is independent of the stack and retained queue.
	return append([]byte(nil),out...)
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

// Only records in a failed exchange lose their speculative waiting period.
// A different outstanding record retains its own original bounded deadline.
func (s *Session) failDNSFeedbackBatch(body []byte) {
	records,err:=decodeDNSFeedback(body)
	if err!=nil || len(records)==0 {return}
	now:=time.Now()
	s.publicationMu.Lock()
	defer s.publicationMu.Unlock()
	s.mu.Lock()
	for _,r:=range records {
		if len(r.plain)==0 {continue}
		if p:=s.pending[r.seq];p!=nil && p.dnsFirst {p.dnsDeadline=now}
	}
	if s.changed!=nil {s.notifyLocked()}
	s.mu.Unlock()
	s.feedbackMu.Lock()
	for _,r:=range records {
		if len(r.plain)==0 {continue}
		if p,ok:=s.feedbackReceipts[r.seq];ok {p.deadline=now;s.feedbackReceipts[r.seq]=p}
	}
	s.feedbackMu.Unlock()
	s.feedbackFailedBatch.Add(1)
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
			if !p.publishing && (!s.dnsFeedbackFresh() || !now.Before(p.deadline)) {
				seq,candidate=id,p
				p.publishing=true
				s.feedbackReceipts[id]=p
				s.removeDNSFeedbackLocked(id)
				break
			}
		}
		s.feedbackMu.Unlock()
		if seq==0 {return nil}
		err:=mail(candidate.wire)
		s.feedbackMu.Lock()
		p:=s.feedbackReceipts[seq]
		if err==nil {
			delete(s.feedbackReceipts,seq)
			s.feedbackFallback.Add(1)
		} else if p.confirmed {
			delete(s.feedbackReceipts,seq)
			s.feedbackConfirmed.Add(1)
			s.feedbackMailAvoided.Add(1)
		} else {
			p.publishing=false
			s.feedbackReceipts[seq]=p
		}
		s.feedbackMu.Unlock()
		if err!=nil {
			if errors.Is(err,ErrCapacity) {return nil}
			return err
		}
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
	Bypassed uint64 `json:"bypassed"`
	Expired uint64 `json:"expired"`
	LeaseMS int64 `json:"lease_ms"`
	Parallel bool `json:"parallel"`
	ParallelOffered uint64 `json:"parallel_offered"`
	FailedBatches uint64 `json:"failed_batches"`
	LocalReceivePressure uint64 `json:"local_receive_pressure"`
}
func (s *Session) DNSFeedbackStats() DNSFeedbackStats {
	return DNSFeedbackStats{Offered:s.feedbackOffered.Load(),Received:s.feedbackReceived.Load(),
		Dropped:s.feedbackDropped.Load(),Confirmed:s.feedbackConfirmed.Load(),MailFallback:s.feedbackFallback.Load(),MailAvoided:s.feedbackMailAvoided.Load(),Bypassed:s.feedbackBypassed.Load(),Expired:s.feedbackExpired.Load(),LeaseMS:s.feedbackLeaseMS.Load(),Parallel:s.feedbackParallel.Load(),ParallelOffered:s.feedbackParallelOffered.Load(),FailedBatches:s.feedbackFailedBatch.Load(),LocalReceivePressure:s.feedbackLocalPressure.Load()}
}

func (s *Session) hasQueuedDNSFeedback() bool {s.feedbackMu.Lock();defer s.feedbackMu.Unlock();return len(s.feedbackConfirmations)+len(s.feedbackQueue)>0}
