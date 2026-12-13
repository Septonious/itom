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
