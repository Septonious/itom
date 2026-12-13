package mailstream

import (
	"testing"
	"time"
)

func TestFeedbackServiceCapacity(t *testing.T) {
	var eligible [20]bool
	now := time.Unix(280, 0)
	l := &IMAPLink{}
	for i := range 15 {
		a := &mailAccountState{}
		eligible[i] = i%2 == 0
		a.controlServiceAt.Store(now.UnixNano())
		a.controlServiceMean.Store(int64(112 * time.Millisecond))
		l.accounts = append(l.accounts, a)
	}
	if d := l.slowFeedbackInterval(eligible, now); d != 28*time.Millisecond {
		t.Fatal(d)
	}
	if d := l.slowFeedbackInterval(eligible, now.Add(4*time.Second)); d != 0 {
		t.Fatal("stale service", d)
	}
	for i := 0; i < 8; i += 2 {
		l.accounts[i].controlServiceMean.Store(int64(20 * time.Millisecond))
	}
	if d := l.slowFeedbackInterval(eligible, now); d != 0 {
		t.Fatal("no slow majority", d)
	}
}
func TestFeedbackServiceOneDeadline(t *testing.T) {
	id := SessionID{5}
	l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, peers: map[string]bool{}, grant: map[string]bool{}}
	l.adaptiveAccounts.Store(true)
	for _, key := range []string{"busy", "next", "full"} {
		l.grant[key], l.peers[key] = true, true
		p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
		p.interactiveTags <- struct{}{}
		a := &mailAccountState{link: l, ready: true, id: id, config: MailAccount{ID: key}, controlWriter: p, feedbackQueue: make(chan mailWork, 16), interactive: make(chan mailWork, 2)}
		a.controlServiceAt.Store(time.Now().UnixNano())
		a.controlServiceMean.Store(int64(110 * time.Millisecond))
		l.accounts = append(l.accounts, a)
	}
	l.accounts[0].controlQueued = 1
	l.accounts[2].controlWriter.interactiveTags <- struct{}{}
	if err := l.SendFeedback(t.Context(), header(sealed, id, 1)); err != nil {
		t.Fatal(err)
	}
	a := l.accounts[1]
	if len(a.feedbackQueue) != 1 {
		t.Fatal("queued behind occupied tags or prior work")
	}
	w := <-a.feedbackQueue
	if w.feedbackUntil.IsZero() {
		t.Fatal("no deadline")
	}
	for _, d := range []time.Duration{0, 5 * time.Millisecond, 28 * time.Millisecond, 50 * time.Millisecond} {
		if got := a.feedbackWait(w, w.feedbackUntil.Add(d-32*time.Millisecond)); got != max(0, 32*time.Millisecond-d) {
			t.Fatal(d, got)
		}
	}
}

func TestRecurringPacketsDoNotConsumeTwoSlowWriters(t *testing.T) {
	now := time.Unix(20, 0)
	l := &IMAPLink{}
	a := &mailAccountState{link: l}
	l.adaptiveAccounts.Store(true)
	a.controlServiceAt.Store(now.UnixNano())
	for ms, want := range map[int]int{12: 20, 59: 20, 60: 60, 110: 110, 200: 125} {
		a.controlServiceMean.Store(int64(time.Millisecond) * int64(ms))
		if a.hedgeAfter(now) != time.Duration(want)*time.Millisecond {
			t.Fatal(ms)
		}
	}
	if a.hedgeAfter(now.Add(4*time.Second)) != 20*time.Millisecond {
		t.Fatal("stale")
	}
	l.adaptiveAccounts.Store(false)
	if a.hedgeAfter(now) != 20*time.Millisecond {
		t.Fatal("legacy")
	}
}

func TestFeedbackPrimaryJoinsOnlyImmediatelyAvailableBurst(t *testing.T) {
	id := SessionID{2}
	for _, occupied := range []bool{false, true} {
		l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, peers: map[string]bool{}, grant: map[string]bool{}}
		l.adaptiveAccounts.Store(true)
		for _, key := range []string{"free", "pending"} {
			l.grant[key], l.peers[key] = true, true
			p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
			l.accounts = append(l.accounts, &mailAccountState{link: l, ready: true, id: id, config: MailAccount{ID: key}, controlWriter: p, feedbackQueue: make(chan mailWork, 16), interactive: make(chan mailWork, 2)})
		}
		a := l.accounts[1]
		l.feedbackAccount, l.feedbackPackets, l.feedbackUntil = 1, 1, time.Now().Add(time.Second)
		a.controlQueued = 1
		if occupied {
			a.controlWriter.interactiveTags <- struct{}{}
		}
		chosen, err := l.send(t.Context(), header(sealed, id, 2), true, nil)
		if err != nil || (chosen == a) == occupied {
			t.Fatal(occupied, err)
		}
		w := <-chosen.interactive
		if w.joinFeedback == occupied || l.feedbackUntil.IsZero() == occupied {
			t.Fatal("turn reset mismatch")
		}
	}
}
