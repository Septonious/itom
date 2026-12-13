package mailstream

import (
	"context"
	"testing"
	"time"
)

// Recreate a saturated CONTROL writer. Keep one APPEND outstanding
// throughout two urgent publications. No idle gap is required to service
// the sixteen expired DATA receipts accepted by this account.
func TestFeedbackProgressWithContinuouslyOccupiedTag(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.closeInteractiveWriter()
	id := SessionID{1}
	l := &IMAPLink{ctx: ctx, identity: "continuous", client: true, attached: id}
	l.adaptiveAccounts.Store(true)
	if err = p.client.Create(l.controlFolder(true), nil).Wait(); err != nil {
		t.Fatal(err)
	}
	a := &mailAccountState{ctx: ctx, link: l, id: id, ready: true, config: accounts[0], controlWriter: p, interactive: make(chan mailWork, 16), feedbackQueue: make(chan mailWork, 16)}
	packets := make([][]byte, 18)
	enqueue := func(i int, feedback bool) {
		b := header(sealed, id, uint64(i+1))
		packets[i] = b
		w := mailWork{target: p, body: b, control: true, feedback: feedback, charge: len(b)*3/2 + 512, queuedAt: time.Now()}
		queue := a.interactive
		if feedback {
			queue = a.feedbackQueue
			w.queuedAt = w.queuedAt.Add(-4 * time.Second)
			w.feedbackUntil = w.queuedAt.Add(32 * time.Millisecond)
		}
		a.mu.Lock()
		a.queuedBytes += w.charge
		a.controlQueued++
		queue <- w
		a.mu.Unlock()
	}
	p.interactiveTags <- struct{}{}
	for i := range 16 {
		enqueue(i, true)
	}
	done := make(chan struct{})
	go func() { defer close(done); a.publishInteractive() }()
	for i := range 2 {
		enqueue(16+i, false)
		for a.controlAppendCount.Load() < uint64(i+1) && ctx.Err() == nil {
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	<-done
	p.interactiveWait.Wait()
	<-p.interactiveTags
	if len(l.Events()) != 18 || a.controlQueued != 0 || a.queuedBytes != 0 || a.controlAppendCount.Load() != 2 {
		t.Fatalf("published=%d/18 appends=%d queued=%d outstanding_charge=%d", len(l.Events()), a.controlAppendCount.Load(), a.controlQueued, a.queuedBytes)
	}
	want := len(encodeMail(packMail(append([][]byte{packets[16]}, packets[:15]...)))) + len(encodeMail(packMail([][]byte{packets[17], packets[15]})))
	if a.feedbackShared.Load() != 16 || a.feedbackPeakUS.Load() < 4000000 {
		t.Fatal("missing feedback queue evidence")
	}
	if a.spent != want {
		t.Fatalf("physical charge=%d want=%d", a.spent, want)
	}
}
