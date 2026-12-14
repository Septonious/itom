package mailstream

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSmallReceiptBorrowingAndRelease(t *testing.T) {
	s := &Session{pending: make(map[uint64]*pendingPacket)}
	s.delivery.adaptive = true
	const wire = 50 + 13 + headerSize + 16
	for i := range 2 * controlReserve {
		if !s.interactiveRoomLocked(50, wire) {
			t.Fatalf("blocked at %d", i)
		}
		if i >= controlReserve && s.interactiveRoomLocked(257, wire+207) {
			t.Fatal("large write borrowed a slot")
		}
		s.addPendingLocked(uint64(i+1), &pendingPacket{priority: true, kind: frameData, wire: make([]byte, wire)}, nil)
	}
	if s.interactiveRoomLocked(50, wire) {
		t.Fatal("unbounded small record borrowing")
	}
	for seq, p := range s.pending {
		s.removePendingLocked(seq, p, false)
	}
	if s.interactivePending != 0 || s.interactiveBytes != 0 || s.pendingBytes != 0 {
		t.Fatal("leaked charge")
	}
	s.interactivePending = controlReserve
	s.interactiveBytes = interactiveReserveBytes
	if s.interactiveRoomLocked(50, wire) {
		t.Fatal("borrowed bytes beyond reserve")
	}
	s.interactiveBytes = 0
	s.pendingBytes = maxPendingBytes - wire + 1
	if s.interactiveRoomLocked(50, wire) {
		t.Fatal("borrowed reserved packet bytes")
	}
	s.pendingBytes = 0
	for i := range maxPendingPackets {
		s.pending[uint64(i)] = nil
	}
	if s.interactiveRoomLocked(50, wire) {
		t.Fatal("borrowed reserved slots")
	}
}

func TestControlBurstJoinsFeedbackWithoutExtending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		id := SessionID{4}
		l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, peers: map[string]bool{}, grant: map[string]bool{}}
		l.adaptiveAccounts.Store(true)
		now := time.Now()
		l.lastInboundBulk.Store(now.UnixNano())
		var allowed [20]bool
		for i := range 8 {
			k := string(rune('a' + i))
			p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
			a := &mailAccountState{ctx: t.Context(), link: l, id: id, ready: true, config: MailAccount{ID: k}, controlWriter: p, feedbackQueue: make(chan mailWork, 16), interactive: make(chan mailWork, 16)}
			a.observeControlPublication(180 * time.Millisecond)
			l.accounts = append(l.accounts, a)
			l.peers[k], l.grant[k], allowed[i] = true, true, true
		}
		if d := l.slowFeedbackInterval(allowed, now); d != maxSlowFeedback {
			t.Fatal(d)
		}
		a := l.accounts[2]
		a.controlQueued = 1
		deadline := now.Add(time.Millisecond)
		l.feedbackAccount, l.feedbackPackets, l.feedbackUntil = 2, 1, deadline
		for i := range 6 {
			chosen, err := l.send(t.Context(), header(sealed, id, uint64(i+1)), true, nil)
			if err != nil || chosen != a {
				t.Fatal(i, err)
			}
		}
		if len(a.interactive) != 6 || !l.burst.until.Equal(deadline) {
			t.Fatal("split joined burst or moved feedback deadline")
		}
		a.waitBurst(<-a.interactive)
		if !time.Now().Equal(deadline) {
			t.Fatal("excess publisher wait")
		}
	})
}
