package mailstream

import (
	"testing"
	"time"
)

func TestReceiptBurstUsesOutboundEvidenceAndRecovers(t *testing.T) {
	id := SessionID{4}
	now := time.Now()
	var allowed [20]bool
	var ranked [20]int
	l := &IMAPLink{}
	l.adaptiveAccounts.Store(true)
	for i, d := range []int{230, 62, 70, 68, 218, 59, 61, 75} {
		a := &mailAccountState{id: id, ready: true, link: l, control: &mailPipe{}, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
		a.controlServiceAt.Store(now.UnixNano())
		a.controlServiceMean.Store(int64(time.Duration(d) * time.Millisecond))
		if i%2 == 1 {
			a.control.latency.Store(int64(170 * time.Millisecond))
		}
		allowed[i] = true
		l.accounts = append(l.accounts, a)
	}
	order := func(at time.Time) []int { return l.publicationOrder(receiptBurst, 0, 0, allowed, nil, &ranked, at) }
	if o := order(now); len(o) != 8 || o[0] != 1 || o[6] != 0 || o[7] != 4 {
		t.Fatal("reader latency confused with writer", o)
	}
	l.accounts[1].round.Store(&verifiedRound{id: id, at: now, elapsed: 750 * time.Millisecond})
	if o := order(now); o[0] != 2 {
		t.Fatal("verified tail ignored", o)
	}
	l.accounts[1].round.Store(&verifiedRound{id: SessionID{9}, at: now, elapsed: 750 * time.Millisecond})
	if o := order(now); o[0] != 1 {
		t.Fatal("prior session contaminated order", o)
	}
	if o := order(now.Add(6 * time.Second)); o != nil {
		t.Fatal("stale writer penalty", o)
	}
	if n := testing.AllocsPerRun(100, func() { order(now) }); n != 0 {
		t.Fatal("allocation per receipt", n)
	}
}

func TestReceiptOrderPreservesOrdinaryRotation(t *testing.T) {
	now := time.Now()
	l := new(IMAPLink)
	var allowed [20]bool
	var ranks [20]int
	for i, ms := range []int{99, 101, 105, 107, 103, 112, 101, 108} {
		a := &mailAccountState{ready: true, link: l, controlWriter: &mailPipe{}}
		a.controlServiceMean.Store(int64(time.Duration(ms) * time.Millisecond))
		a.controlServiceAt.Store(now.UnixNano())
		l.accounts = append(l.accounts, a)
		allowed[i] = true
	}
	for i := range 8 {
		o := l.publicationOrder(receiptBurst, i, 0, allowed, nil, &ranks, now)
		if len(o) != 8 || o[0] != i {
			t.Fatal("receipt concentrated", i, o)
		}
	}
}
