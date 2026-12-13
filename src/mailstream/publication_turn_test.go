package mailstream

import (
	"testing"
	"time"
)

func TestHomePublicationTurn(t *testing.T) {
	now := time.Unix(120, 0)
	for _, tc := range []struct {
		name                   string
		gap                    time.Duration
		startup, packets, want int
		adaptive               bool
	}{
		{"same group", maxBulkCoalesce, 0, 8, 2, true},
		{"partial turn", 16 * time.Millisecond, 0, 8, 0, true},
		{"completed turn", 16 * time.Millisecond, 0, 0, 2, true},
		{"initial flight", 16 * time.Millisecond, 1024, 2, 2, true},
		{"new epoch", 2 * time.Second, 0, 2, 2, true},
		{"legacy", 16 * time.Millisecond, 0, 8, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := IMAPLink{accounts: make([]*mailAccountState, 3), bulkAccount: 2, bulkPackets: tc.packets, bulkBytes: tc.packets * 16384, bulkStartupBytes: tc.startup}
			l.lastBulk.Store(now.Add(-tc.gap).UnixNano())
			l.adaptiveAccounts.Store(tc.adaptive)
			if got := l.startBulkTurn(now); got != tc.want {
				t.Fatal(got)
			}
			if tc.want == 0 && (l.bulkBytes != 0 || l.bulkPackets != 0 || l.bulkStartupBytes != 0) {
				t.Fatal("stale occupancy or restarted first flight")
			}
			if tc.gap > time.Second && l.bulkStartupBytes != initialDeliveryWindow {
				t.Fatal("missing startup")
			}
		})
	}
}

func TestHomeFeedbackDeadline(t *testing.T) {
	now := time.Unix(120, 0)
	l := &IMAPLink{}
	l.adaptiveAccounts.Store(true)
	a := mailAccountState{link: l}
	l.lastInboundBulk.Store(now.UnixNano())
	a.controlServiceMean.Store(int64(76 * time.Millisecond))
	a.controlServiceAt.Store(now.UnixNano())
	for _, tc := range []struct{ age, want time.Duration }{{0, 12}, {5, 7}, {13, 0}, {100, 0}} {
		w := mailWork{feedback: true, queuedAt: now.Add(-tc.age * time.Millisecond)}
		if got := a.feedbackWait(w, now); got != tc.want*time.Millisecond {
			t.Fatal(tc.age, got)
		}
	}
	w := mailWork{feedback: true, queuedAt: now}
	if got := a.feedbackWait(w, now.Add(time.Second)); got != 2*time.Millisecond {
		t.Fatal("idle", got)
	}
	a.controlServiceMean.Store(int64(30 * time.Millisecond))
	if got := a.feedbackWait(w, now); got != 2*time.Millisecond {
		t.Fatal("fast", got)
	}
	a.controlServiceMean.Store(int64(90 * time.Millisecond))
	a.controlServiceAt.Store(now.Add(-4 * time.Second).UnixNano())
	if got := a.feedbackWait(w, now); got != 2*time.Millisecond {
		t.Fatal("stale", got)
	}
}

func TestHomePacingClosesOnlyOnePartialTurn(t *testing.T) {
	id := SessionID{4}
	l := &IMAPLink{attached: id, accounts: make([]*mailAccountState, 8), bulkAccount: 1, bulkPackets: 4, bulkBytes: 128 << 10}
	l.adaptiveAccounts.Store(true)
	l.closePacedTurn(SessionID{2})
	if l.bulkAccount != 1 {
		t.Fatal("obsolete generation")
	}
	l.closePacedTurn(id)
	l.closePacedTurn(id)
	if l.bulkAccount != 2 || l.bulkPackets != 0 || l.bulkBytes != 0 {
		t.Fatal("partial turn was not closed exactly once")
	}
}

func TestHomeInboundCannotExtendWriterTurn(t *testing.T) {
	l := &IMAPLink{}
	l.lastBulk.Store(42)
	a := &mailAccountState{link: l}
	p := &mailPipe{}
	a.dataCallback(p)
	p.onPacket(make([]byte, 8192))
	if l.lastBulk.Load() != 42 || l.lastInboundBulk.Load() != 0 || a.downBytes.Load() != 8192 {
		t.Fatal("receive changed writer clock or authenticated demand")
	}
}
