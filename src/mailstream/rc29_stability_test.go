package mailstream

import (
	"context"
	"errors"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
)

func TestControlCollectionProofBeforeInventoryAndGenerationChange(t *testing.T) {
	id:=SessionID{1}
	l:=&IMAPLink{client:true}
	a:=&mailAccountState{link:l,config:MailAccount{ID:"a01"},spent:200,reserved:200}
	l.accounts=[]*mailAccountState{a}
	a.maintenance.epoch=id
	a.maintenance.writes=map[imap.UID]controlWrite{10:{validity:7,bytes:100},20:{validity:7,bytes:100}}
	a.maintenance.controlBytes=200
	proof:=func(validity,uid uint32)frame{return frame{kind:frameControlCollected,data:putWatermark([]byte("a01"),uidWatermark{validity,uid})}}
	if err:=l.applyMaintenance(id,proof(7,10));!errors.Is(err,ErrCapacity) {
		t.Fatalf("premature proof not deferred: %v",err)
	}
	if a.spent!=200 || a.maintenance.proofDeferred!=1 {t.Fatal("premature refund")}
	a.maintenance.initialOut=uidWatermark{7,0}
	if err:=l.applyMaintenance(id,proof(6,999));err!=nil {t.Fatalf("obsolete generation interrupted session: %v",err)}
	if a.spent!=200 || a.maintenance.proofRejected!=1 || a.maintenance.deleted.Validity!=0 {
		t.Fatal("obsolete generation changed the ledger")
	}
	if err:=l.applyMaintenance(id,proof(0,10));!errors.Is(err,ErrProtocol) {t.Fatal("accepted malformed proof",err)}
	if err:=l.applyMaintenance(id,proof(7,10));err!=nil {t.Fatal(err)}
	if a.spent!=100 || a.maintenance.controlBytes!=100 || len(a.maintenance.writes)!=1 {t.Fatal("exact verified refund missing")}
	if err:=l.applyMaintenance(id,proof(7,10));err!=nil || a.spent!=100 {t.Fatal("double refund",err)}
}

func TestControlCollectionReportRequiresCurrentGeneration(t *testing.T) {
	id:=SessionID{2}
	l:=&IMAPLink{attached:id}
	a:=&mailAccountState{link:l,config:MailAccount{ID:"a01"},control:&mailPipe{validity:7}}
	l.accounts=[]*mailAccountState{a}
	a.maintenance.epoch=id
	a.control.cursor.Store(30)
	a.maintenance.clearedIn=uidWatermark{6,10}
	a.maintenance.remoteStartOut=uidWatermark{7,5}
	for _,f:=range l.maintenanceFrames(id) {
		if f.kind==frameControlCollected {t.Fatal("old mailbox proof published")}
	}
	a.maintenance.clearedIn=uidWatermark{7,31}
	for _,f:=range l.maintenanceFrames(id) {
		if f.kind==frameControlCollected {t.Fatal("proof beyond current read cursor published")}
	}
	a.maintenance.clearedIn=uidWatermark{7,10}
	found:=false
	for _,f:=range l.maintenanceFrames(id) {
		if f.kind==frameControlCollected {found=true}
	}
	if !found {t.Fatal("valid current-generation proof lost")}
}

func TestDNSFeedbackIsolatedBatchFallback(t *testing.T) {
	s:=&Session{ctx:context.Background(),pending:map[uint64]*pendingPacket{},
		feedbackReceipts:map[uint64]dnsReceiptFallback{},changed:make(chan struct{}),wake:make(chan struct{},1)}
	s.feedbackLimit.Store(feedbackCompactMax)
	s.noteDNSFeedback()
	s.feedbackLeaseMS.Store(180)
	plain,err:=(frame{kind:frameReceipt,data:receiptBytes(1,2,3)}).encode()
	if err!=nil {t.Fatal(err)}
	if !s.offerDNSFeedback(frameReceipt,7,plain,[]byte("affected")) {t.Fatal("admission")}
	body:=s.takeDNSFeedback(feedbackCompactMax)
	if !s.offerDNSFeedback(frameReceipt,8,plain,[]byte("unrelated")) {t.Fatal("admission")}
	deadline:=s.feedbackReceipts[8].deadline
	s.failDNSFeedbackBatch(body)
	if !s.dnsFeedbackFresh() || !s.feedbackReceipts[8].deadline.Equal(deadline) {
		t.Fatal("isolated loss invalidated unrelated feedback")
	}
	if s.feedbackReceipts[7].deadline.After(time.Now()) {t.Fatal("affected batch did not fall back")}
	count:=0
	if err:=s.flushDNSReceiptFallbacks(func(b []byte)error{
		count++
		if string(b)!="affected" {t.Fatal("unrelated receipt fell back")}
		return nil
	});err!=nil || count!=1 {t.Fatal("fallback",err,count)}
}

func TestDNSFeedbackParallelOptionHasNoReceiptFallbackDebt(t *testing.T) {
	s:=&Session{ctx:context.Background(),feedbackReceipts:map[uint64]dnsReceiptFallback{}}
	s.feedbackLimit.Store(feedbackCompactMax)
	s.noteDNSFeedback()
	if s.DNSFeedbackStats().Parallel {t.Fatal("parallel defaults to enabled")}
	s.feedbackParallel.Store(true)
	plain,err:=(frame{kind:frameReceipt,data:receiptBytes(1,2,3)}).encode()
	if err!=nil {t.Fatal(err)}
	if !s.offerDNSFeedback(frameReceipt,7,plain,[]byte("already admitted to mail")) {t.Fatal("parallel copy refused")}
	if len(s.feedbackReceipts)!=0 || s.DNSFeedbackStats().ParallelOffered!=1 {t.Fatal("parallel copy created fallback debt")}
	s.confirmDNSReceipt(7)
	if s.DNSFeedbackStats().MailAvoided!=0 {t.Fatal("parallel copy falsely counted mail avoidance")}
	cfg:=DNSConfig{Domain:"t.test",Resolvers:[]string{"127.0.0.1"},ParallelFeedback:true}
	wire,err:=encodeDNSGrant([]byte("accounts"),&cfg)
	if err!=nil {t.Fatal(err)}
	_,granted,err:=decodeDNSGrant(wire)
	if err!=nil || granted==nil || !granted.ParallelFeedback {t.Fatal("authenticated mode grant lost",err)}
}
