package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestControlTurnPrediction(t *testing.T) {
	now := time.Unix(10, 0)
	cost := func(age time.Duration, queued int) time.Duration {
		return nextControlCost(now, 100*time.Millisecond, now.Add(-age).UnixNano(), queued)
	}
	near := cost(90*time.Millisecond, 1)
	if near >= cost(time.Millisecond, 0) || near >= cost(time.Second, 0) || near >= cost(-time.Second, 0) || near >= cost(90*time.Millisecond, 15) {
		t.Fatal("mishandled fresh, stalled, clock reversal or full turn")
	}
}

func TestControlWakePreservesRealSlotAndCancellation(t *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		l := &IMAPLink{}
		l.adaptiveAccounts.Store(true)
		a := &mailAccountState{ctx: ctx, link: l}
		now := time.Now()
		a.observeControlPublication(120 * time.Millisecond)
		p := &mailPipe{interactiveTags: make(chan struct{}, 2), controlReleased: make(chan struct{}, 1)}
		p.interactiveTags <- struct{}{}
		p.controlReleased <- struct{}{} // stale wake left by the preceding command
		done := make(chan struct{})
		go func() { p.waitControlTurn(a, now.Add(time.Millisecond)); close(done) }()
		select {
		case <-done:
			cancel()
			t.Fatal("stale wake bypassed active command")
		case <-time.After(5 * time.Millisecond):
		}
		if cancelFirst {
			cancel()
		} else {
			p.releaseControlTag()
		}
		select {
		case <-done:
		case <-time.After(80 * time.Millisecond):
			cancel()
			t.Fatal("failed to wake")
		}
		cancel()
		if (len(p.interactiveTags) > 0) != cancelFirst {
			t.Fatal("wait stole a tag")
		}
	}
}
