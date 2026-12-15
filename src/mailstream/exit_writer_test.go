package mailstream

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// Rounded CONTROL APPEND medians on the primary during the two exit runs.
// Keep the slow writers in the grant to exercise the real fallback scans.
func exitWriters(t *testing.T) (*IMAPLink, [20]bool) {
	id := SessionID{4}
	l := &IMAPLink{ctx: t.Context(), attached: id, grantSession: id, peerSession: id, peers: map[string]bool{}, grant: map[string]bool{}}
	l.adaptiveAccounts.Store(true)
	var allowed [20]bool
	for i, ms := range []int{62, 55, 79, 71, 64, 62, 73, 63} {
		key := fmt.Sprintf("a%02d", i+1)
		p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
		a := &mailAccountState{ctx: t.Context(), config: MailAccount{ID: key}, link: l, id: id, ready: true, controlWriter: p, interactive: make(chan mailWork, 32)}
		a.observeControlPublication(time.Duration(ms) * time.Millisecond)
		l.accounts = append(l.accounts, a)
		allowed[i], l.grant[key], l.peers[key] = true, true, true
	}
	return l, allowed
}

func TestControlBurstMeasuredExitTrain(t *testing.T) {
	for _, uniform := range []bool{false, true} {
		t.Run(fmt.Sprintf("uniform=%t", uniform), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l, _ := exitWriters(t)
				if uniform {
					for _, a := range l.accounts {
						a.controlServiceMean.Store(int64(55 * time.Millisecond))
					}
				}
				start := time.Now()
				l.lastInboundBulk.Store(start.UnixNano())
				for n := range 6 {
					if err := l.Send(t.Context(), header(sealed, l.attached, uint64(n+1)), true); err != nil {
						t.Fatal(err)
					}
					time.Sleep(200 * time.Microsecond)
				}
				writers, records := 0, 0
				for _, a := range l.accounts {
					if len(a.interactive) > 0 {
						writers++
					}
					records += len(a.interactive)
				}
				t.Logf("6 sends, %d writers, %d records", writers, records)
				if writers != 1 || records != 6 {
					t.Fatal("split short train")
				}
				a := l.accounts[l.burst.index]
				if !uniform && a != l.accounts[1] {
					t.Fatal("missed fast writer")
				}
				work := <-a.interactive
				a.waitBurst(work)
				if elapsed := time.Since(start); elapsed != 2*time.Millisecond {
					t.Fatal("unexpected gather wait", elapsed)
				}
			})
		})
	}
}

func TestInteractiveMeasuredExitRotation(t *testing.T) {
	l, allowed := exitWriters(t)
	now := time.Now()
	var ranked [20]int
	order := func(class publicationClass, start int, turn uint64) []int {
		return l.publicationOrder(class, start, turn, allowed, nil, &ranked, now)
	}
	for _, class := range []publicationClass{idleRecord, loadedRecord} {
		for i := range 40 {
			o := order(class, i%8, uint64(i))
			if len(o) != 8 || o[0] != 1 {
				t.Fatalf("class %d turn %d ranked %v", class, i, o)
			}
		}
		if n := testing.AllocsPerRun(100, func() { order(class, 0, 1) }); n != 0 {
			t.Fatal("writer order allocated", n)
		}
	}
	// A queued record costs more than the service difference.
	l.accounts[1].interactive <- mailWork{}
	if order(loadedRecord, 0, 1)[0] == 1 {
		t.Fatal("ignored queued record")
	}
	<-l.accounts[1].interactive
	l.accounts[1].controlServiceAt.Store(now.Add(-16 * time.Second).UnixNano())
	if order(idleRecord, 0, 1)[0] == 1 {
		t.Fatal("stale service preferred")
	}
	for i := range 4 {
		allowed[i] = false
	}
	if order(idleRecord, 0, 0) != nil {
		t.Fatal("removed sparse exploration")
	}
}

func TestInteractiveReceiptKeepsExitFallback(t *testing.T) {
	l, allowed := exitWriters(t)
	var ranked [20]int
	rank := func() []int { return l.publicationOrder(receiptBurst, 1, 1, allowed, nil, &ranked, time.Now()) }
	l.accounts[6].controlServiceMean.Store(int64(250 * time.Millisecond))
	if o := rank(); !slices.Equal(o, []int{2, 3, 4, 5, 7, 0, 1, 6}) {
		t.Fatal("quick writer must remain ahead of stalled writer", o)
	}
	for _, a := range l.accounts {
		a.controlServiceMean.Store(int64(65 * time.Millisecond))
	}
	if o := rank(); o[0] != 1 {
		t.Fatal("equal pool lost rotation", o)
	}
}

func TestInteractiveExitJoinHasImmediateFallback(t *testing.T) {
	for _, kind := range []string{"available", "busy", "full", "stale", "near-tie", "delayed", "replaced", "urgent"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l, _ := exitWriters(t)
				now := time.Now()
				l.lastInboundBulk.Store(now.UnixNano())
				l.feedbackPackets, l.feedbackAccount = 1, 2
				l.feedbackUntil = now.Add(16 * time.Millisecond)
				quick, open := l.accounts[1], l.accounts[2]
				open.controlQueued = 1
				want := open
				switch kind {
				case "available":
					want = quick
				case "busy":
					want = l.accounts[0]
					quick.controlWriter.interactiveTags <- struct{}{}
				case "full":
					quick.spent = prototypePhysicalBudget
				case "stale":
					quick.controlServiceAt.Store(now.Add(-4 * time.Second).UnixNano())
				case "near-tie":
					open.controlServiceMean.Store(int64(64 * time.Millisecond))
				case "delayed":
					want = l.accounts[0]
					quick.controlServiceJitter.Store(int64(52 * time.Millisecond))
				case "replaced":
					quick.id = SessionID{9}
				case "urgent":
					l.burst = controlTurn{session: l.attached, index: 2, until: now.Add(controlBurst)}
				}
				picked, err := l.send(t.Context(), header(sealed, l.attached, 1), true, nil)
				if err != nil {
					t.Fatal(err)
				}
				w := <-picked.interactive
				// Joining a receipt closes its reservation. An urgent batch or
				// independent turn must leave the receipt deadline unchanged.
				join := want == open && kind != "urgent"
				deadline := now.Add(16 * time.Millisecond)
				if join {
					deadline = time.Time{}
				}
				if picked != want || w.joinFeedback != join || time.Now() != now || l.feedbackAccount != 2 || !l.feedbackUntil.Equal(deadline) {
					t.Fatalf("picked %s join %v deadline %v", picked.config.ID, w.joinFeedback, l.feedbackUntil)
				}
			})
		})
	}
}
