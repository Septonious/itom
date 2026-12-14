package mailstream

import (
	"testing"
	"time"
)

// Eight pinned medians from the paired direct Wi-Fi capture. Give the
// two worst paths the quickest local APPEND so the metrics disagree.
func fieldDeliveryLink(t *testing.T, now time.Time) *IMAPLink {
	id := SessionID{14}
	paths := map[string]bool{}
	l := &IMAPLink{client: true, ctx: t.Context(), attached: id, peerSession: id, grantSession: id, grant: paths, peers: paths}
	l.adaptiveAccounts.Store(true)
	for i, ms := range []int{172, 164, 413, 385, 182, 172, 230, 149} {
		name := string(rune('a' + i))
		paths[name] = true
		a := &mailAccountState{link: l, id: id, ready: true, config: MailAccount{ID: name}, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}, interactive: make(chan mailWork, 4), feedbackQueue: make(chan mailWork, 4)}
		a.recordRound(id, now, time.Duration(ms)*time.Millisecond)
		app := 75 * time.Millisecond
		if i == 2 || i == 3 {
			app = 55 * time.Millisecond
		}
		a.observeControlPublication(app)
		l.accounts = append(l.accounts, a)
	}
	return l
}

func TestInteractiveDelayedReaderFallback(t *testing.T) {
	for _, loaded := range []bool{false, true} {
		for _, feedback := range []bool{false, true} {
			l := fieldDeliveryLink(t, time.Now())
			if loaded {
				l.lastBulk.Store(time.Now().UnixNano())
			}
			send := func(seq uint64) *mailAccountState {
				t.Helper()
				l.feedbackAt = time.Time{}
				l.burst = controlTurn{}
				a, err := l.sendClassMode(t.Context(), header(sealed, l.attached, seq), true, nil, false, feedback, false)
				if err != nil {
					t.Fatal(err)
				}
				queue := a.interactive
				if feedback {
					queue = a.feedbackQueue
				}
				select {
				case <-queue:
				default:
					t.Fatal("wrong control queue")
				}
				a.controlQueued--
				return a
			}
			for seq := uint64(1); seq <= 80; seq++ {
				if a := send(seq); a == l.accounts[2] || a == l.accounts[3] {
					t.Fatalf("loaded %t feedback %t turn %d chose slow reader", loaded, feedback, seq)
				}
			}
			for i, a := range l.accounts {
				a.ready = i == 2
			}
			if send(81) != l.accounts[2] {
				t.Fatal("preference prevented fallback")
			}
			if l.accounts[2].delayedControlSkips.Load() == 0 || l.accounts[2].delayedControlFallbacks.Load() != 1 {
				t.Fatal("missing scan or fallback evidence")
			}
		}
	}
}

func TestInteractiveDelayedReaderHistory(t *testing.T) {
	now := time.Now()
	l := fieldDeliveryLink(t, now)
	var allowed [20]bool
	for i := range l.accounts {
		allowed[i] = true
	}
	slow := func(at time.Time) [20]bool { return l.delayedControlPaths(l.attached, allowed, at) }
	if got := slow(now); got != ([20]bool{2: true, 3: true}) {
		t.Fatal(got)
	}
	if n := testing.AllocsPerRun(100, func() { slow(now) }); n != 0 {
		t.Fatal(n)
	}
	if slow(now.Add(6*time.Second)) != ([20]bool{}) || slow(now.Add(-time.Millisecond)) != ([20]bool{}) {
		t.Fatal("expired or future observation")
	}
	for i := 1; i <= 3; i++ {
		at := now.Add(time.Duration(i) * time.Second)
		l.accounts[2].recordRound(l.attached, at, 160*time.Millisecond)
		if slow(at)[2] != (i < 3) {
			t.Fatal("unexpected recovery", i)
		}
	}
	l.accounts[3].recordRound(SessionID{1}, now, 700*time.Millisecond)
	if slow(now)[3] {
		t.Fatal("cross generation")
	}
	l.accounts[3].recordRound(l.attached, now, 160*time.Millisecond)
	if slow(now)[3] {
		t.Fatal("carried previous history")
	}
	for _, a := range l.accounts {
		a.recordRound(l.attached, now.Add(4*time.Second), 550*time.Millisecond)
	}
	if slow(now.Add(4*time.Second)) != ([20]bool{}) {
		t.Fatal("common delay")
	}
	for i := 4; i < 8; i++ {
		allowed[i] = false
	}
	l.accounts[2].recordRound(l.attached, now.Add(4*time.Second), time.Second)
	if slow(now.Add(4 * time.Second))[2] {
		t.Fatal("insufficient peers")
	}
}
