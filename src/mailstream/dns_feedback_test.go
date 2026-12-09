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
