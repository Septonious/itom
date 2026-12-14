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

func TestQuietWriterBiasIsLimitedToFreshComparableRounds(t *testing.T) {
	id := SessionID{4}
	now := time.Now()
	l := &IMAPLink{client: true}
	l.adaptiveAccounts.Store(true)
	var allowed [20]bool
	var ranked [20]int
	for i, ms := range []int{185, 179, 161, 190, 154, 149, 211, 172} {
		a := &mailAccountState{id: id, ready: true, link: l, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
		a.controlServiceAt.Store(now.Add(-time.Second).UnixNano())
		a.controlServiceMean.Store(int64(65 * time.Millisecond))
		a.round.Store(&verifiedRound{id: id, at: now, elapsed: time.Duration(ms) * time.Millisecond})
		l.accounts = append(l.accounts, a)
		allowed[i] = true
	}
	order := func(class publicationClass, at time.Time) []int {
		return l.publicationOrder(class, 0, 1, allowed, nil, &ranked, at)
	}
	// The two fast lanes fall in the same 5 ms bucket. Preserve rotation.
	if o := order(idleRecord, now); o[0] != 4 || o[1] != 5 || o[7] != 6 {
		t.Fatal("ignored recent round", o)
	}
	if n := testing.AllocsPerRun(100, func() { order(idleRecord, now) }); n != 0 {
		t.Fatal(n)
	}
	for _, class := range []publicationClass{loadedRecord, receiptBurst} {
		if o := order(class, now); o[0] != 0 {
			t.Fatal("changed loaded rotation", o)
		}
	}
	l.client = false
	if o := order(idleRecord, now); o[0] != 0 {
		t.Fatal("server order changed", o)
	}
	l.client = true
	if o := order(idleRecord, now.Add(6*time.Second)); o[0] != 0 {
		t.Fatal("stale", o)
	}
	if o := order(idleRecord, now.Add(-time.Millisecond)); o[0] != 0 {
		t.Fatal("future", o)
	}
	for _, a := range l.accounts[:4] {
		a.id = SessionID{2}
	}
	if o := order(idleRecord, now); o[0] != 0 {
		t.Fatal("mixed generation or too few peers", o)
	}
}
