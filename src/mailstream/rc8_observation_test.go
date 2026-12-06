package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestRC8PacingAdmissionCountersDoNotChangeRate(t *testing.T) {
	now := time.Now()
	w := deliveryWindow{adaptive: true, rate: 20_000_000, saturatedBase: 200 * time.Millisecond, controlBase: 100 * time.Millisecond}
	rate, capped := w.pacingDecision(now)
	if rate != 16_000_000 || !capped || rate != w.pacingRate(now) {
		t.Fatal(rate, capped)
	}
	w.pacer.observeAdmission(100, rate, capped)
	w.rate = 10_000_000
	rate, capped = w.pacingDecision(now)
	if rate != 13_000_000 || capped {
		t.Fatal(rate, capped)
	}
	w.pacer.observeAdmission(200, rate, capped)
	w.rate = 0
	rate, capped = w.pacingDecision(now)
	if rate != 0 || capped {
		t.Fatal(rate, capped)
	}
	w.pacer.observeAdmission(300, rate, capped)
	if w.pacer.admittedWireBytes != 600 || w.pacer.pacedWireBytes != 300 || w.pacer.homeCappedWireBytes != 100 {
		t.Fatal(w.pacer)
	}
}

func TestRC8IdleSweepDoesNotRestartOnEveryPage(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, e := openMailPipe(ctx, accounts[0])
	if e != nil {
		t.Fatal(e)
	}
	defer p.close()
	l := &IMAPLink{identity: "rc8-idle-sweep", reclaimer: NewReclamationCoordinator()}
	in := seedCollectionFolder(t, p, l.controlFolder(false), 1)
	seedCollectionFolder(t, p, l.controlFolder(true), 1)
	reader := &mailPipe{validity: in.validity}
	reader.cursor.Store(1)
	a := &mailAccountState{ctx: ctx, link: l, config: accounts[0], control: reader}
	old := []string{l.segmentFolder(SessionID{1}, true, 0), l.segmentFolder(SessionID{2}, true, 0)}
	for _, name := range old {
		seedCollectionFolder(t, p, name, 65)
	}
	foreign := "itom-protected-legacy-up-session-v2"
	seedCollectionFolder(t, p, foreign, 1)
	m := &a.maintenance
	m.lastIdle = time.Now().Add(-time.Minute)
	m.inventoried = true
	m.folderIndex = 7
	a.collectionPaged = true
	// Simulate each leased idle maintenance turn after a completed previous sweep.
	for i := 0; i < 20; i++ {
		m.beginIdleSweep(time.Now())
		if _, e = a.maintenanceStep(ctx, p, true); e != nil {
			t.Fatal(e)
		}
		if !m.lastIdle.IsZero() {
			break
		}
	}
	if m.lastIdle.IsZero() || m.folderIndex != len(old) || m.emptiedFolders != uint64(len(old)) {
		t.Fatalf("idle progress incomplete: index=%d emptied=%d", m.folderIndex, m.emptiedFolders)
	}
	for _, name := range old {
		box, e := p.client.Select(name, nil).Wait()
		if e != nil || box.NumMessages != 0 {
			t.Fatal("retired messages remain", name, e)
		}
	}
	box, e := p.client.Select(foreign, nil).Wait()
	if e != nil || box.NumMessages != 1 {
		t.Fatal("foreign mailbox changed", e)
	}
}
