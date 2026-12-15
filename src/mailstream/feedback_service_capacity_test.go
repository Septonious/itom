package mailstream

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// Model the measured 68 ms tagged service with eight independent serial
// writers. Count routing turns under sustained receipt demand. A turn is
// the opportunity to coalesce, not a promise about provider delivery.
func TestHomeFeedbackReservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		id := SessionID{6}
		grant := map[string]bool{}
		link := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, peers: grant, grant: grant}
		link.adaptiveAccounts.Store(true)
		const service = 68 * time.Millisecond
		for i := range 8 {
			name := fmt.Sprintf("a%02d", i+1)
			grant[name] = true
			p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
			a := &mailAccountState{link: link, id: id, ready: true, config: MailAccount{ID: name}, controlWriter: p, feedbackQueue: make(chan mailWork, 16), interactive: make(chan mailWork, 2)}
			a.control = &mailPipe{}
			a.control.latency.Store(int64(6 * time.Millisecond))
			a.control.latencyAt.Store(time.Now().UnixNano())
			a.controlServiceMean.Store(int64(service))
			a.controlServiceAt.Store(time.Now().UnixNano())
			link.accounts = append(link.accounts, a)
		}
		var allowed [20]bool
		for i := range link.accounts {
			allowed[i] = true
		}
		if d := link.slowFeedbackInterval(allowed, time.Now()); d != 0 {
			t.Fatal("idle delay", d)
		}
		link.lastBulk.Store(time.Now().UnixNano())
		turns := 0
		var prev uint64
		for i := range 125 {
			if i%25 == 0 {
				link.lastBulk.Store(time.Now().UnixNano())
			}
			if err := link.SendFeedback(t.Context(), header(sealed, id, uint64(i+1))); err != nil {
				t.Fatal(err)
			}
			selected := link.feedbackAccount
			if i == 0 || prev != selected {
				turns++
			}
			prev = selected
			a := link.accounts[selected]
			w := <-a.feedbackQueue
			a.controlQueued--
			a.queuedBytes -= w.charge
			time.Sleep(8 * time.Millisecond)
		}
		occupied := time.Duration(turns) * service
		t.Logf("%d routing turns, %.1f%% of serial writer time", turns, 100*float64(occupied)/float64(8*time.Second))
		if occupied > 4*time.Second+service || turns < 40 {
			t.Fatal("feedback share", turns)
		}
		time.Sleep(301 * time.Millisecond)
		if d := link.slowFeedbackInterval(allowed, time.Now()); d != 0 {
			t.Fatal("stale bulk", d)
		}
	})
}
