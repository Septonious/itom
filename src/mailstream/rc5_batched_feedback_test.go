package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestRC5SeparateFeedbackQueueAdmission(t *testing.T) {
	ctx := context.Background()
	id := SessionID{1}
	l := &IMAPLink{ctx: ctx, attached: id}
	a := &mailAccountState{link: l, id: id, ready: true, fast: make(chan mailWork, 8), interactive: make(chan mailWork, 8), feedbackQueue: make(chan mailWork, 2), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
	l.accounts = []*mailAccountState{a}
	send := func(seq uint64) error { return l.SendFeedback(ctx, header(sealed, id, seq)) }
	if err := send(1); err != nil || len(a.fast) != 1 {
		t.Fatal("idle path changed", err)
	}
	l.lastBulk.Store(time.Now().UnixNano())
	for _, seq := range []uint64{2, 3} {
		if err := send(seq); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.feedbackQueue) != 2 || len(a.interactive) != 0 || len(a.fast) != 1 {
		t.Fatal("incorrect queue isolation")
	}
	if err := send(4); err != ErrCapacity {
		t.Fatal("feedback overflow must backpressure", err)
	}
	if _, err := l.sendClassMode(ctx, header(sealed, id, 5), true, nil, false, false, false); err != nil || len(a.interactive) != 1 {
		t.Fatal("feedback consumed interactive queue", err)
	}
	if a.controlQueued != 4 {
		t.Fatal("incorrect reserved messages", a.controlQueued)
	}
}

func TestRC5FeedbackBatchPublishesOneChargedContainer(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.closeInteractiveWriter()
	id := SessionID{1}
	l := &IMAPLink{ctx: ctx, identity: "rc5-feedback-fixture", client: true, attached: id}
	if err = p.client.Create(l.controlFolder(true), nil).Wait(); err != nil {
		t.Fatal(err)
	}
	a := &mailAccountState{ctx: ctx, link: l, id: id, ready: true, config: accounts[0], controlWriter: p}
	works := make([]mailWork, 0, 4)
	packets := make([][]byte, 0, 4)
	for i := 1; i <= 4; i++ {
		body := header(sealed, id, uint64(i))
		packets = append(packets, body)
		charge := len(body)*3/2 + 512
		works = append(works, mailWork{body: body, control: true, feedback: true, target: p, charge: charge})
		a.queuedBytes += charge
		a.controlQueued++
	}
	want := len(encodeMail(packMail(packets)))
	if err = a.writeInteractiveBatch(works); err != nil {
		t.Fatal(err)
	}
	p.interactiveWait.Wait()
	if p.keepaliveNeeded(time.Now().Add(-time.Minute), time.Now()) {
		t.Fatal("tagged feedback APPEND did not refresh its physical pipe")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.controlQueued != 0 || a.queuedBytes != 0 || a.spent != want || a.reserved != want || a.controlAppendCount.Load() != 1 {
		t.Fatalf("wrong batch accounting queued=%d/%d spent=%d reserve=%d appends=%d want=%d", a.controlQueued, a.queuedBytes, a.spent, a.reserved, a.controlAppendCount.Load(), want)
	}
	if a.controlMessageReservationsLocked() != 1 {
		t.Fatal("one physical APPEND must consume one message", a.controlMessageReservationsLocked())
	}
	if len(l.Events()) != len(works) {
		t.Fatal("lost packet attribution")
	}
}

func TestRC35ReceiveOnlyBulkUsesFeedbackWriter(t *testing.T) {
    ctx:=context.Background()
    id:=SessionID{1}
    l:=&IMAPLink{ctx:ctx,attached:id}
    a:=&mailAccountState{link:l,id:id,ready:true,fast:make(chan mailWork,8),
        interactive:make(chan mailWork,8),feedbackQueue:make(chan mailWork,8),
        controlWriter:&mailPipe{interactiveTags:make(chan struct{},2)}}
    l.accounts=[]*mailAccountState{a}
    l.lastInboundBulk.Store(time.Now().UnixNano())
    if l.lastBulk.Load()!=0 {t.Fatal("not a receive-only case")}
    if err:=l.SendFeedback(ctx,header(sealed,id,1));err!=nil {t.Fatal(err)}
    if len(a.feedbackQueue)!=1 || len(a.fast)!=0 || len(a.interactive)!=0 {t.Fatal("receive-only feedback was not isolated")}
    l.lastInboundBulk.Store(time.Now().Add(-time.Second).UnixNano())
    if err:=l.SendFeedback(ctx,header(sealed,id,2));err!=nil {t.Fatal(err)}
    if len(a.fast)!=1 || len(a.feedbackQueue)!=1 {t.Fatal("quiet fallback path changed")}
}

func TestRC35UnpublishedReceiptMergeBounded(t *testing.T) {
    batch:=make([]uint64,0,maxReceiptEntries)
    for i:=1;i<=maxReceiptEntries;i++ {
        var added bool
        batch,added=mergeUnpublishedReceipt(batch,uint64(i))
        if !added {t.Fatal("lost exact receipt",i)}
        if next,duplicate:=mergeUnpublishedReceipt(batch,uint64(i));duplicate || len(next)!=i {t.Fatal("duplicate consumed a slot",i)}
    }
    if next,added:=mergeUnpublishedReceipt(batch,99999);added || len(next)!=maxReceiptEntries {t.Fatal("receipt cap exceeded")}
    for i,seq:=range batch {if seq!=uint64(i+1) {t.Fatal("receipt identity changed")}}
}
