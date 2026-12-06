package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestRC5FeedbackUsesIdleIndependentPublisherOnlyUnderBulk(t *testing.T) {
	ctx := context.Background()
	id := SessionID{1}
	l := &IMAPLink{ctx: ctx, attached: id}
	a := &mailAccountState{link: l, id: id, ready: true, fast: make(chan mailWork, 8), interactive: make(chan mailWork, 8), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
	l.accounts = []*mailAccountState{a}
	send := func(seq uint64) {
		t.Helper()
		if err := l.SendFeedback(ctx, header(sealed, id, seq)); err != nil {
			t.Fatal(err)
		}
	}
	send(1)
	if len(a.fast) != 1 || len(a.interactive) != 0 {
		t.Fatal("idle path changed")
	}
	l.lastBulk.Store(time.Now().UnixNano())
	send(2)
	if len(a.fast) != 1 || len(a.interactive) != 1 {
		t.Fatal("bulk feedback did not bypass DATA actor")
	}
	// New feedback must not pile up on the independent publisher.
	send(3)
	if len(a.fast) != 2 || len(a.interactive) != 1 {
		t.Fatal("feedback queued behind interactive work")
	}
	work := <-a.interactive
	if !work.feedback || work.target != a.controlWriter {
		t.Fatal("incorrect ownership")
	}
	a.controlWriter.interactiveTags <- struct{}{}
	send(4)
	if len(a.fast) != 3 || len(a.interactive) != 0 {
		t.Fatal("feedback consumed interactive headroom")
	}
	<-a.controlWriter.interactiveTags
	l.lastBulk.Store(time.Now().Add(-time.Second).UnixNano())
	send(5)
	if len(a.fast) != 4 || len(a.interactive) != 0 {
		t.Fatal("idle restoration failed")
	}
}
