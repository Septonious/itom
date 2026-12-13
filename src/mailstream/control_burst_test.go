package mailstream

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSlowControlBurstAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		id := SessionID{4}
		l := &IMAPLink{ctx: t.Context(), attached: id, grantSession: id, peerSession: id, peers: map[string]bool{}, grant: map[string]bool{}}
		l.adaptiveAccounts.Store(true)
		now := time.Now()
		for _, key := range []string{"a", "b", "c"} {
			p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
			a := &mailAccountState{ctx: t.Context(), config: MailAccount{ID: key}, link: l, id: id, ready: true, controlWriter: p, interactive: make(chan mailWork, 32)}
			a.observeControlPublication(110 * time.Millisecond)
			l.accounts = append(l.accounts, a)
			l.grant[key], l.peers[key] = true, true
			if !a.burstCutoff(now).IsZero() {
				t.Fatal("idle delay")
			}
		}
		l.lastInboundBulk.Store(now.UnixNano())
		send := func(n uint64) {
			if e := l.Send(t.Context(), header(sealed, id, n), true); e != nil {
				t.Fatal(e)
			}
		}
		for n := range 6 {
			send(uint64(n + 1))
			time.Sleep(200 * time.Microsecond)
		}
		a := l.accounts[l.burst.index]
		if len(a.interactive) != 6 || !l.burst.until.Equal(now.Add(controlBurst)) {
			t.Fatal("split burst or sliding deadline", len(a.interactive), l.burst)
		}
		head := <-a.interactive
		a.waitBurst(head)
		if time.Since(now) != controlBurst {
			t.Fatal("failed to charge elapsed time")
		}
		send(7)
		if l.accounts[l.burst.index] == a {
			t.Fatal("expired batch captured later record")
		}
		b := l.accounts[l.burst.index]
		l.grant[b.config.ID] = false
		send(8)
		if len(b.interactive) != 1 {
			t.Fatal("stale hint bypassed changed grant")
		}
	})
}

func TestControlTurnAdmissionGuards(t *testing.T) {
	l := &IMAPLink{}
	l.adaptiveAccounts.Store(true)
	p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
	a := &mailAccountState{link: l, controlWriter: p, interactive: make(chan mailWork, 16)}
	now := time.Now()
	l.lastBulk.Store(now.UnixNano())
	a.observeControlPublication(20 * time.Millisecond)
	now = time.Now()
	if !a.burstCutoff(now).IsZero() {
		t.Fatal("delayed fast writer")
	}
	a.controlServiceMean.Store(int64(100 * time.Millisecond))
	if !a.burstCutoff(now.Add(time.Second)).IsZero() {
		t.Fatal("stale bulk")
	}
	p.interactiveTags <- struct{}{}
	p.controlStarted.Store(now.Add(-90 * time.Millisecond).UnixNano())
	if !a.canJoinTurnLocked(p, now) || a.canJoinTurnLocked(p, now.Add(time.Second)) || !a.burstCutoff(now).IsZero() {
		t.Fatal("busy writer scheduling")
	}
	for range 12 {
		a.interactive <- mailWork{}
	}
	if a.canJoinTurnLocked(p, now) {
		t.Fatal("overfilled busy writer")
	}
}
