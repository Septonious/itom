package mailstream

import (
	"context"
	"testing"
	"time"
)

// A slow provider can hold both tag slots across several interactive
// writes. The next publication should include the already queued records
// without asking any sender to wait for another APPEND turn.
func TestInteractiveCoalesceAcrossTagWait(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.closeInteractiveWriter()
	id := SessionID{1}
	l := &IMAPLink{ctx: ctx, identity: "slot-fixture", client: true, attached: id}
	if err = p.client.Create(l.controlFolder(true), nil).Wait(); err != nil {
		t.Fatal(err)
	}
	q := make(chan mailWork, 8)
	a := &mailAccountState{ctx: ctx, link: l, id: id, ready: true, config: accounts[0], controlWriter: p, interactive: q}
	packets := make([][]byte, 4)
	for i := range packets {
		packets[i] = header(sealed, id, uint64(i+1))
		a.queuedBytes += len(packets[i])*3/2 + 512
		a.controlQueued++
	}
	send := func(b []byte) {
		q <- mailWork{target: p, body: b, control: true, charge: len(b)*3/2 + 512, queuedAt: time.Now().Add(-time.Millisecond)}
	}
	for range cap(p.interactiveTags) {
		p.interactiveTags <- struct{}{}
	}
	done := make(chan struct{})
	go func() { defer close(done); a.publishInteractive() }()
	defer func() { cancel(); <-done }()
	send(packets[0])
	for a.interactiveQueueUS.Load() == 0 && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	for _, b := range packets[1:] {
		send(b)
	}
	<-p.interactiveTags
	for a.controlAppendCount.Load() == 0 && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	p.interactiveWait.Wait()
	if count := a.controlAppendCount.Load(); count != 1 || a.controlQueued != 0 || a.queuedBytes != 0 || len(l.Events()) != len(packets) || a.spent != len(encodeMail(packMail(packets))) {
		t.Fatalf("appends=%d queued=%d records=%d", count, a.controlQueued, len(l.Events()))
	}
}
