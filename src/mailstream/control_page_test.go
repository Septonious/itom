package mailstream

import (
	imap "github.com/emersion/go-imap/v2"
	"testing"
)

func TestLiveControlPageReturnsToFullSizeUnderPressure(t *testing.T) {
	a := &mailAccountState{link: &IMAPLink{}}
	if got := a.controlPageLimitLocked(false, false); got != 64 {
		t.Fatal(got)
	}
	if a.controlPageLimitLocked(true, false) != collectionPageSize || a.controlPageLimitLocked(false, true) != collectionPageSize {
		t.Fatal("historical work slowed")
	}
	a.maintenance.initialMessages = controlMessageLimit / 2
	if a.controlPageLimitLocked(false, false) != collectionPageSize {
		t.Fatal("count pressure deferred")
	}
	a.maintenance.initialMessages = 0
	a.maintenance.incomingBytes = controlCollectionBytes
	if a.controlPageLimitLocked(false, false) != collectionPageSize {
		t.Fatal("byte pressure deferred")
	}
	a.collectionPageLimit = 8
	if a.controlPageLimitLocked(false, false) != 8 {
		t.Fatal("pressure erased retry limit")
	}
	a.maintenance.incomingBytes = 0
	if a.controlPageLimitLocked(false, false) != 8 {
		t.Fatal("optional page erased retry limit")
	}
}

func TestLiveControlPageRetainsUnconsumedTail(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	p, err := openMailPipe(t.Context(), accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	folder := "itom3-small-control-v7-c2s"
	r := seedCollectionFolder(t, p, folder, 150)
	target := uidWatermark{r.validity, 130}
	a := &mailAccountState{link: &IMAPLink{}}
	c := NewReclamationCoordinator()
	for i, want := range []uint64{64, 64, 2} {
		proof, n, done, e := p.collectPrefix(c, folder, target, false, a.controlPageLimitLocked(false, false))
		if e != nil || n != want || done != (i == 2) || proof.UID != min(130, uint32(i+1)*64) {
			t.Fatal(proof, n, done, e)
		}
	}
	selected, e := p.client.Select(folder, nil).Wait()
	if e != nil || selected.NumMessages != 20 {
		t.Fatal(selected, e)
	}
}

func TestLiveControlPageTracksBothLedgers(t *testing.T) {
	a := &mailAccountState{link: &IMAPLink{}}
	a.link.adaptiveAccounts.Store(true)
	check := func(want uint64) {
		t.Helper()
		if got := a.controlPageLimitLocked(false, false); got != want {
			t.Fatalf("page %d, want %d", got, want)
		}
	}
	check(16)
	if a.controlPageLimitLocked(false, true) != collectionPageSize || a.controlPageLimitLocked(true, false) != collectionPageSize {
		t.Fatal("history or idle restricted")
	}
	a.controlQueued = controlMessageLimit / 4
	check(64)
	a.controlQueued = 0
	a.maintenance.reads = make(map[imap.UID]controlWrite)
	for i := 1; i <= controlMessageLimit/4; i++ {
		a.maintenance.reads[imap.UID(i)] = controlWrite{}
	}
	check(64)
	a.maintenance.incomingBytes = controlCollectionBytes
	check(collectionPageSize)
	a.collectionPageLimit = 8
	check(8)
}

func TestLiveControlPageSmallUIDFence(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	p, err := openMailPipe(t.Context(), accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	folder := "itom3-small-control-v7-c2s"
	r := seedCollectionFolder(t, p, folder, 51)
	target := uidWatermark{r.validity, 35}
	a := &mailAccountState{link: &IMAPLink{}}
	a.link.adaptiveAccounts.Store(true)
	c := NewReclamationCoordinator()
	for i, want := range []uint64{16, 16, 3} {
		proof, n, done, e := p.collectPrefix(c, folder, target, false, a.controlPageLimitLocked(false, false))
		if e != nil || n != want || done != (i == 2) || proof.UID != min(35, uint32(i+1)*16) {
			t.Fatal(proof, n, done, e)
		}
	}
	selected, e := p.client.Select(folder, nil).Wait()
	if e != nil || selected.NumMessages != 16 {
		t.Fatal(selected, e)
	}
}
