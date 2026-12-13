package mailstream

import (
	"testing"
	"time"
)

// Both the housekeeping actor and the independent publisher can occupy
// an APPEND writer. Preserve coalescing once the first item finds a home.
func TestControlWriterFreshBurstAndFallback(t *testing.T) {
	for _, feedback := range []bool{false, true} {
		id := SessionID{1}
		l := &IMAPLink{ctx: t.Context(), attached: id}
		l.adaptiveAccounts.Store(true)
		l.peerSession = id
		l.peers = map[string]bool{"actor": true, "tag": true, "idle": true}
		l.lastBulk.Store(time.Now().UnixNano())
		for _, name := range []string{"actor", "tag", "idle"} {
			p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
			l.accounts = append(l.accounts, &mailAccountState{link: l, ready: true, id: id, config: MailAccount{ID: name}, controlWriter: p, interactive: make(chan mailWork, 4), feedbackQueue: make(chan mailWork, 4)})
		}
		l.accounts[0].controlWriter.actorControlActive.Store(1)
		l.accounts[1].controlWriter.interactiveTags <- struct{}{}
		send := func(seq uint64) *mailAccountState {
			t.Helper()
			a, e := l.sendClassMode(t.Context(), header(sealed, id, seq), true, nil, false, feedback, false)
			if e != nil {
				t.Fatal(e)
			}
			return a
		}
		if a := send(1); a != l.accounts[2] {
			t.Fatalf("feedback=%t chose %s with idle writer available", feedback, a.config.ID)
		}
		l.accounts[2].controlWriter.interactiveTags <- struct{}{}
		l.accounts[0].controlWriter.actorControlActive.Store(0)
		if feedback {
			l.feedbackAt = time.Now()
			if a := send(2); a != l.accounts[2] {
				t.Fatal("split admitted burst")
			}
			l.feedbackAt = time.Time{}
			if a := send(3); a != l.accounts[0] {
				t.Fatal("next burst lost rotation")
			}
		}
		for _, a := range l.accounts {
			a.controlWriter.actorControlActive.Store(1)
		}
		l.feedbackAt = time.Time{}
		send(4) // An advisory hint cannot cause loss.
	}
}

func TestCommittedIdleFeedbackPreservesInteractiveTag(t *testing.T) {
	id := SessionID{1}
	l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, grant: map[string]bool{"a": true}, peers: map[string]bool{"a": true}}
	l.adaptiveAccounts.Store(true)
	a := &mailAccountState{link: l, id: id, ready: true, config: MailAccount{ID: "a"}, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}, fast: make(chan mailWork, 4), interactive: make(chan mailWork, 2), feedbackQueue: make(chan mailWork, 1)}
	l.accounts = []*mailAccountState{a}
	// The same committed session retains the independent feedback publisher
	// after returning to idle. The feedback queue cannot consume urgent slots.
	l.lastBulk.Store(time.Now().Add(-4 * time.Second).UnixNano())
	send := func(seq uint64) error { return l.SendFeedback(t.Context(), header(sealed, id, seq)) }
	if err := send(1); err != nil || len(a.feedbackQueue) != 1 || len(a.fast) != 0 {
		t.Fatal("idle feedback shared DATA writer", err)
	}
	if err := send(2); err != ErrCapacity {
		t.Fatal("full feedback queue did not backpressure", err)
	}
	if err := l.Send(t.Context(), header(sealed, id, 3), true); err != nil || len(a.interactive) != 1 {
		t.Fatal("urgent slot consumed", err)
	}
	l.grantChanging = true
	if err := send(4); err != nil || len(a.fast) != 1 {
		t.Fatal("transient grant changed admission", err)
	}
	if a.controlQueued != 3 {
		t.Fatal("incorrect reservation", a.controlQueued)
	}
}

func TestPublisherKeepaliveUsesOnlySamePipeConfirmation(t *testing.T) {
	now := time.Unix(1000, 0)
	old := now.Add(-time.Minute)
	p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
	p.interactiveTags <- struct{}{}
	if !p.keepaliveNeeded(old, now) {
		t.Fatal("unconfirmed command suppressed keepalive")
	}
	if p.keepaliveNeeded(now.Add(-time.Second), now) {
		t.Fatal("recent writer was pinged")
	}
	p.interactiveAckAt.Store(now.Add(-time.Second).UnixNano())
	if p.keepaliveNeeded(old, now) {
		t.Fatal("redundant NOOP after successful APPEND")
	}
	if !(&mailPipe{}).keepaliveNeeded(old, now) {
		t.Fatal("confirmation leaked to replacement")
	}
	if !p.keepaliveNeeded(old, now.Add(29*time.Second)) {
		t.Fatal("expired confirmation suppressed keepalive")
	}
	p.interactiveAckAt.Store(now.Add(time.Second).UnixNano())
	if !p.keepaliveNeeded(old, now) {
		t.Fatal("clock reversal suppressed keepalive")
	}
}

func TestHomeAvoidBusyOptionalMirror(t *testing.T) {
	id := SessionID{2}
	l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, grant: map[string]bool{"a": true, "b": true}, peers: map[string]bool{"a": true, "b": true}}
	l.adaptiveAccounts.Store(true)
	for _, name := range []string{"a", "b"} {
		a := &mailAccountState{link: l, id: id, ready: true, config: MailAccount{ID: name}, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}, fast: make(chan mailWork, 4), interactive: make(chan mailWork, 4), feedbackQueue: make(chan mailWork, 4)}
		l.accounts = append(l.accounts, a)
	}
	first, other := l.accounts[0], l.accounts[1]
	other.controlQueued = 1 // Already dequeued, not yet holding a tag.
	if _, e := l.send(t.Context(), header(sealed, id, 4), true, first); e == nil || len(other.interactive) > 0 {
		t.Fatal("optional copy joined occupied queue")
	}
	other.controlQueued = 0
	if a, e := l.send(t.Context(), header(sealed, id, 5), true, first); e != nil || a != other {
		t.Fatal("empty alternate was not used", e)
	}
	first.controlQueued = 1
	if _, e := l.send(t.Context(), header(sealed, id, 6), true, nil); e != nil {
		t.Fatal("busy hint caused loss", e)
	}
}
