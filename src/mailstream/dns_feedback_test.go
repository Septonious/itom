package mailstream

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestCompactDNSFeedbackBatches(t *testing.T) {
	ping,err:=(frame{kind:framePing,offset:17}).encode()
	if err!=nil {t.Fatal(err)}
	window,err:=(frame{kind:frameWindow,stream:1,offset:65536,data:[]byte{2,0,0,0}}).encode()
	if err!=nil {t.Fatal(err)}
	var body []byte
	for _,r:=range []dnsFeedbackRecord{{seq:1,plain:ping},{seq:2,plain:window},{seq:3}} {
		var ok bool
		body,ok=appendDNSFeedback(body,r,feedbackCompactMax)
		if !ok {t.Fatal("did not pack control batch")}
	}
	if len(body)>len(ping)+len(window)+6 {t.Fatal("unnecessary framing",len(body))}
	s:=&Session{ctx:context.Background(),feedbackInput:make(chan []dnsFeedbackRecord,1)}
	if err=s.acceptDNSFeedback(body);err!=nil {t.Fatal(err)}
	got:=<-s.feedbackInput
	if len(got)!=3 || !bytes.Equal(got[0].plain,ping) || !bytes.Equal(got[1].plain,window) || len(got[2].plain)!=0 {
		t.Fatal("incorrect decoded records")
	}
	if err=s.acceptDNSFeedback(body[:len(body)-1]);err==nil {t.Fatal("accepted truncated batch")}
	data,_:=(frame{kind:frameData,stream:1,data:[]byte{7}}).encode()
	bad,_:=appendDNSFeedback(nil,dnsFeedbackRecord{seq:5,plain:data},feedbackCompactMax)
	if err=s.acceptDNSFeedback(bad);err==nil {t.Fatal("accepted application DATA")}
	open,_:=(frame{kind:frameOpen,stream:1,data:[]byte("private.test:443")}).encode()
	bad,_=appendDNSFeedback(nil,dnsFeedbackRecord{seq:6,plain:open},feedbackCompactMax)
	if err=s.acceptDNSFeedback(bad);err==nil {t.Fatal("accepted user destination")}
}

func TestDNSFeedbackReceiptConfirmationAndFallback(t *testing.T) {
	s:=&Session{ctx:context.Background(),feedbackReceipts:make(map[uint64]dnsReceiptFallback)}
	s.feedbackLimit.Store(feedbackCompactMax)
	s.noteDNSFeedback()
	plain,err:=(frame{kind:frameReceipt,data:[]byte{0,0,0,0,0,0,0,1}}).encode()
	if err!=nil {t.Fatal(err)}
	if !s.offerDNSFeedback(frameReceipt,7,plain,[]byte("fallback1")) ||
		!s.offerDNSFeedback(frameReceipt,8,plain,[]byte("fallback2")) {t.Fatal("receipt admission")}
	body:=s.takeDNSFeedback(feedbackCompactMax)
	got,err:=decodeDNSFeedback(body)
	if err!=nil || len(got)!=2 {t.Fatal("receipt packing",err)}
	s.confirmDNSReceipt(7)
	time.Sleep(feedbackFallbackDelay+time.Millisecond)
	count:=0
	err=s.flushDNSReceiptFallbacks(func(b []byte)error{
		count++
		if string(b)!="fallback2" {t.Fatal("confirmed receipt published through mail")}
		return nil
	})
	if err!=nil || count!=1 || s.DNSFeedbackStats().Confirmed!=1 || s.DNSFeedbackStats().MailFallback!=1 {
		t.Fatal("incorrect fallback",s.DNSFeedbackStats(),err)
	}
}

func TestDNSFeedbackDeadlineBudget(t *testing.T) {
	if lease:=feedbackLeaseForRate(24,37*time.Millisecond);lease<170*time.Millisecond || lease>180*time.Millisecond {
		t.Fatalf("unexpected 24-QPS lease: %v",lease)
	}
	for _,rate:=range []int{8,12} {
		if lease:=feedbackLeaseForRate(rate,37*time.Millisecond);lease!=feedbackMaxLease {
			t.Fatalf("one useful delivery opportunity rejected at %d QPS: %v",rate,lease)
		}
	}
	if lease:=feedbackLeaseForRate(24,75*time.Millisecond);lease!=feedbackMaxLease {t.Fatal("moderate RTT should remain eligible",lease)}
	if lease:=feedbackLeaseForRate(24,130*time.Millisecond);lease!=0 {t.Fatal("admitted unusable delivery opportunity",lease)}
	s:=&Session{ctx:context.Background(),feedbackReceipts:make(map[uint64]dnsReceiptFallback)}
	s.feedbackLimit.Store(feedbackCompactMax)
	s.noteDNSFeedback()
	plain,err:=(frame{kind:frameReceipt,data:receiptBytes(1,2,3)}).encode()
	if err!=nil {t.Fatal(err)}
	s.feedbackLeaseMS.Store(-1)
	if s.offerDNSFeedback(frameReceipt,7,plain,[]byte("mail")) {t.Fatal("admitted during closed timing budget")}
	s.feedbackLeaseMS.Store(180)
	if lease:=s.offerDNSFeedbackLease(frameReceipt,8,plain,[]byte("mail"));lease!=180*time.Millisecond {t.Fatal("wrong lease",lease)}
	s.feedbackLeaseMS.Store(-1)
	if got:=s.takeDNSFeedback(feedbackCompactMax);len(got)!=0 {t.Fatal("stale speculative batch transmitted")}
	count:=0
	if err:=s.flushDNSReceiptFallbacks(func(b []byte)error{count++;return nil});err!=nil || count!=1 {t.Fatal("failure did not cause immediate fallback",err,count)}
}
func TestDNSFeedbackAdmissionDoesNotQueueBeyondNextBatch(t *testing.T) {
	s:=&Session{ctx:context.Background(),feedbackReceipts:make(map[uint64]dnsReceiptFallback)}
	s.feedbackLimit.Store(7)
	s.noteDNSFeedback()
	plain,err:=(frame{kind:framePing,offset:17}).encode()
	if err!=nil {t.Fatal(err)}
	if !s.offerDNSFeedback(framePing,1,plain,nil) {t.Fatal("first record refused")}
	if s.offerDNSFeedback(framePing,2,plain,nil) {t.Fatal("admitted beyond next batch")}
	s.cancelDNSFeedback(1)
	if !s.offerDNSFeedback(framePing,2,plain,nil) {t.Fatal("canceled record retained budget")}
}

func TestDNSFeedbackFallbackConfirmationRace(t *testing.T) {
	for _,result:=range []error{nil,ErrCapacity} {
		s:=&Session{ctx:context.Background(),feedbackReceipts:make(map[uint64]dnsReceiptFallback)}
		s.feedbackReceipts[7]=dnsReceiptFallback{wire:[]byte("mail"),deadline:time.Now().Add(-time.Millisecond)}
		err:=s.flushDNSReceiptFallbacks(func([]byte)error{
			s.confirmDNSReceipt(7)
			return result
		})
		if err!=nil {t.Fatal(err)}
		stats:=s.DNSFeedbackStats()
		if stats.MailAvoided+stats.MailFallback!=1 || len(s.feedbackReceipts)!=0 {
			t.Fatalf("double counted or retained fallback obligation: %+v",stats)
		}
		if result==nil && stats.MailFallback!=1 || result!=nil && stats.MailAvoided!=1 {
			t.Fatalf("incorrect fallback publication result: %+v",stats)
		}
	}
}

func TestDNSFeedbackRecoveryAfterStaleAdmission(t *testing.T) {
	s:=&Session{ctx:context.Background(),feedbackReceipts:make(map[uint64]dnsReceiptFallback)}
	s.feedbackLimit.Store(feedbackCompactMax)
	s.feedbackLeaseMS.Store(-1)
	s.noteDNSFeedback()
	plain,err:=(frame{kind:framePing,offset:17}).encode()
	if err!=nil {t.Fatal(err)}
	if s.offerDNSFeedback(framePing,1,plain,nil) {t.Fatal("admitted while closed")}
	// A recovered authenticated exchange reopens admission even at a rate
	// where the old two-exchange estimate could never fit.
	s.feedbackLeaseMS.Store(feedbackLeaseForRate(8,37*time.Millisecond).Milliseconds())
	s.noteDNSFeedback()
	if lease:=s.offerDNSFeedbackLease(framePing,2,plain,nil);lease!=200*time.Millisecond {t.Fatal("recovery or ping deadline failed",lease)}
	if len(s.takeDNSFeedback(feedbackCompactMax))==0 {t.Fatal("no feedback after recovery")}
	for generation:=1;generation<=6;generation++ {
		if !dnsMonitorCanRetry(true,generation) {t.Fatal("feedback recovery latched",generation)}
	}
	if dnsMonitorCanRetry(false,2) {t.Fatal("changed probe-only restart policy")}
}
