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
	for _, uniform := range []time.Duration{0, 55 * time.Millisecond, 60 * time.Millisecond} {
		t.Run(fmt.Sprintf("uniform=%v", uniform), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l, _ := exitWriters(t)
				if uniform != 0 {
					for _, a := range l.accounts {
						a.controlServiceMean.Store(int64(uniform))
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
				if records != 6 {
					t.Fatalf("queued %d records", records)
				}
				// Only a measured service time of at least 60 ms opens a
				// gather window. The measured train starts on the 55 ms writer.
				wantWriters, wantQueued, cutoff := 1, 6, 2*time.Millisecond
				switch uniform {
				case 0:
					if len(l.accounts[1].interactive) != 1 || !(<-l.accounts[1].interactive).burstUntil.IsZero() {
						t.Fatal("delayed the first fast writer")
					}
					wantWriters, wantQueued, cutoff = 2, 5, cutoff+200*time.Microsecond
				case 55 * time.Millisecond:
					if writers != 6 || !l.burst.until.IsZero() {
						t.Fatal("gathered a fast train", writers, l.burst)
					}
					return
				}
				a := l.accounts[l.burst.index]
				if writers != wantWriters || len(a.interactive) != wantQueued {
					t.Fatal("split slow train", writers, len(a.interactive))
				}
				a.waitBurst(<-a.interactive)
				if elapsed := time.Since(start); elapsed != cutoff {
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
			if class == idleRecord && i%8 == 0 {
				if o != nil {
					t.Fatal("lost quiet exploration", o)
				}
				continue
			}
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

func TestInteractiveExitWriterDispersion(t *testing.T) {
	l, allowed := exitWriters(t)
	// The alternating writer has a lower mean than the stable 62 ms
	// writer. Charging its measured deviation reverses their order.
	volatile := l.accounts[1]
	for range 16 {
		volatile.observeControlPublication(75 * time.Millisecond)
		volatile.observeControlPublication(35 * time.Millisecond)
	}
	stable := l.accounts[0].controlServiceMean.Load()
	mean, jitter := volatile.controlServiceMean.Load(), volatile.controlServiceJitter.Load()
	if mean >= stable || mean+jitter <= stable {
		t.Fatalf("expected the measured deviation to matter: %v + %v", time.Duration(mean), time.Duration(jitter))
	}
	var ranked [20]int
	for _, class := range []publicationClass{idleRecord, loadedRecord} {
		order := l.publicationOrder(class, 0, 1, allowed, nil, &ranked, time.Now())
		if len(order) != 8 || order[0] != 0 || slices.Index(order, 1) <= 0 {
			t.Fatalf("class %d lost stable preference or volatile fallback: %v", class, order)
		}
	}
}

func TestInteractiveReceiptKeepsExitFallback(t *testing.T) {
	l, allowed := exitWriters(t)
	var ranked [20]int
	rank := func() []int { return l.publicationOrder(receiptBurst, 1, 1, allowed, nil, &ranked, time.Now()) }
	l.accounts[6].controlServiceMean.Store(int64(250 * time.Millisecond))
	if o := rank(); !slices.Equal(o, []int{1, 2, 3, 4, 5, 7, 0, 6}) {
		t.Fatal("keep rotation and demote only the stalled writer", o)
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
					// Prefer a usable open receipt over a faster empty writer.
				case "busy":
					want = quick
					open.controlWriter.interactiveTags <- struct{}{}
				case "full":
					want = quick
					open.spent = prototypePhysicalBudget
				case "stale":
					open.controlServiceAt.Store(now.Add(-4 * time.Second).UnixNano())
				case "near-tie":
					open.controlServiceMean.Store(int64(64 * time.Millisecond))
				case "delayed":
					open.controlServiceJitter.Store(int64(52 * time.Millisecond))
				case "replaced":
					want = quick
					open.id = SessionID{9}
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
