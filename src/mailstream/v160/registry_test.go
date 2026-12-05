package v160

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

func ledger(t *testing.T) (*Registry, Lease, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "registry.db")
	r, e := OpenRegistry(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.RegisterUser("abcd"); e != nil {
		t.Fatal(e)
	}
	l, e := r.Begin(Key{"abcd", 1})
	if e != nil {
		t.Fatal(e)
	}
	if e = r.Activate(l); e != nil {
		t.Fatal(e)
	}
	return r, l, p
}
func makeSlot(t *testing.T, r *Registry, l Lease, kind Traffic, acct string) FolderLease {
	t.Helper()
	fl, e := r.Prepare(l, acct, Folder{l.Key, kind, 0})
	if e != nil {
		t.Fatal(e)
	}
	if e = r.ConfirmCreated(fl, 1, 0); e != nil {
		t.Fatal(e)
	}
	return fl
}
func sizes(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = 100
	}
	return s
}
func TestV160MailboxHardCaps(t *testing.T) {
	for _, kind := range []Traffic{DataUp, ControlUp} {
		t.Run(kind.String(), func(t *testing.T) {
			r, l, _ := ledger(t)
			defer r.Close()
			fl := makeSlot(t, r, l, kind, "acct")
			rs, e := r.Reserve(fl, sizes(kind.OrdinaryLimit()), false)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = r.Reserve(fl, sizes(1), false); !errors.Is(e, ErrCapacity) {
				t.Fatal("ordinary ceiling", e)
			}
			for i, res := range rs {
				if i%2 == 0 {
					e = r.UnknownAppend(res)
				} else {
					e = r.ConfirmAppend(res, 1, uint32(i+1))
				}
				if e != nil {
					t.Fatal(e)
				}
			}
			if e = r.CancelUnsent(rs[0]); e == nil {
				t.Fatal("unknown append refunded")
			}
			if kind.Capacity() > kind.OrdinaryLimit() {
				if _, e = r.Reserve(fl, sizes(128), true); e != nil {
					t.Fatal(e)
				}
			}
			if _, e = r.Reserve(fl, sizes(1), true); !errors.Is(e, ErrCapacity) {
				t.Fatal("hard cap", e)
			}
			u, e := r.Usage(fl)
			if e != nil || u.Messages != kind.Capacity() || u.Uncertain == 0 {
				t.Fatal(u, e)
			}
			if e = r.Seal(fl, true); e == nil {
				t.Fatal("sealed unreceipted live data")
			}
			if e = r.Fence(l); e != nil {
				t.Fatal(e)
			}
			if e = r.Release(l); e == nil {
				t.Fatal("released before cleanup")
			}
			if e = r.Seal(fl, true); e != nil {
				t.Fatal(e)
			}
			if e = r.VerifyDeleted(fl, false); e == nil {
				t.Fatal("refunded without absence proof")
			}
			if e = r.VerifyDeleted(fl, true); e != nil {
				t.Fatal(e)
			}
			if e = r.Release(l); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestV160RegistryMultiDeviceCrash(t *testing.T) {
	r, l, p := ledger(t)
	other, e := r.Begin(Key{"abcd", 2})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Begin(l.Key); !errors.Is(e, ErrConflict) {
		t.Fatal("collision", e)
	}
	if e = r.Activate(other); e != nil {
		t.Fatal(e)
	}
	f1 := makeSlot(t, r, l, DataUp, "same")
	f2 := makeSlot(t, r, other, ControlDown, "same")
	rs, e := r.Reserve(f1, sizes(3), false)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.ConfirmAppend(rs[0], 1, 1); e != nil {
		t.Fatal(e)
	}
	if e = r.Fence(l); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Reserve(f2, sizes(1), false); e != nil {
		t.Fatal("other device affected", e)
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	r, e = OpenRegistry(p)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	u, e := r.Usage(f1)
	if e != nil || u.Confirmed != 1 || u.Uncertain != 2 {
		t.Fatal(u, e)
	}
	if _, e = r.Reserve(f1, sizes(1), false); e == nil {
		t.Fatal("stale producer writes")
	}
	if e = r.CancelUnsent(rs[1]); e == nil {
		t.Fatal("crash uncertainty refunded")
	}
	if _, e = r.Begin(l.Key); !errors.Is(e, ErrConflict) {
		t.Fatal("reused dirty session")
	}
	if e = r.Seal(f1, true); e != nil {
		t.Fatal(e)
	}
	if e = r.VerifyDeleted(f1, true); e != nil {
		t.Fatal(e)
	}
	if e = r.Release(l); e != nil {
		t.Fatal(e)
	}
	newL, e := r.Begin(l.Key)
	if e != nil || newL.Epoch == l.Epoch {
		t.Fatal(e)
	}
	if e = r.Fence(l); !errors.Is(e, ErrConflict) {
		t.Fatal("old epoch accepted", e)
	}
	u, e = r.Usage(f2)
	if e != nil || u.Uncertain != 1 {
		t.Fatal("other device cleanup", u, e)
	}
}
func TestV160ConcurrentReservation(t *testing.T) {
	r, l, _ := ledger(t)
	defer r.Close()
	fl := makeSlot(t, r, l, DataDown, "acct")
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 32 {
				_, e := r.Reserve(fl, []int{100}, false)
				if e != nil && !errors.Is(e, ErrCapacity) {
					t.Error(e)
				}
			}
		}()
	}
	wg.Wait()
	u, e := r.Usage(fl)
	if e != nil || u.Messages != 256 || u.Bytes != 25600 {
		t.Fatal(u, e)
	}
}
func TestV160SlotReuseFence(t *testing.T) {
	r, l, _ := ledger(t)
	defer r.Close()
	f := makeSlot(t, r, l, DataUp, "acct")
	rs, e := r.Reserve(f, []int{128}, false)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.ConfirmAppend(rs[0], 2, 1); !errors.Is(e, ErrConflict) {
		t.Fatal("UIDVALIDITY mismatch", e)
	}
	if e = r.ConfirmAppend(rs[0], 1, 1); e != nil {
		t.Fatal(e)
	}
	if e = r.Receipt(rs[0]); e != nil {
		t.Fatal(e)
	}
	if e = r.Seal(f, true); e != nil {
		t.Fatal(e)
	}
	if e = r.VerifyDeleted(f, true); e != nil {
		t.Fatal(e)
	}
	next := makeSlot(t, r, l, DataUp, "acct")
	if next.Generation == f.Generation {
		t.Fatal("slot generation reused")
	}
	if e = r.UnknownAppend(rs[0]); !errors.Is(e, ErrConflict) {
		t.Fatal("stale callback accepted", e)
	}
}

// Force a capacity failure within concurrent grouped callbacks. Bolt may retry
// successful callbacks, so no rolled-back reservation ID may escape twice.
func TestV160DurablePublicationBatchRollback(t *testing.T) {
	r, l, p := ledger(t)
	r.SetPublicationBatching(true)
	fl := makeSlot(t, r, l, DataUp, "acct")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ids := map[uint64]bool{}
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 12 {
				rs, e := r.Reserve(fl, []int{100}, false)
				if errors.Is(e, ErrCapacity) {
					continue
				}
				if e != nil {
					t.Error(e)
					continue
				}
				if len(rs) != 1 {
					t.Errorf("invalid replayed reservation count: %d", len(rs))
					continue
				}
				mu.Lock()
				if ids[rs[0].ID] {
					t.Error("duplicate reservation")
				}
				ids[rs[0].ID] = true
				mu.Unlock()
				if e = r.ConfirmAppend(rs[0], 1, uint32(rs[0].ID)); e != nil {
					t.Error(e)
				}
			}
		}()
	}
	wg.Wait()
	if len(ids) != 256 {
		t.Fatal("reservation cap", len(ids))
	}
	u, e := r.Usage(fl)
	if e != nil || u.Confirmed != 256 || u.Bytes != 25600 {
		t.Fatal(u, e)
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := OpenRegistry(p)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	u, e = reopened.Usage(fl)
	if e != nil || u.Confirmed != 256 || u.Bytes != 25600 {
		t.Fatal("durable confirmation", u, e)
	}
}

// A stalled durable writer must not release provisional IDs. Work queued
// behind it is admitted as a group when the transaction can complete.
func TestV160PublicationQueueWaitsForDurableCommit(t *testing.T) {
	r, l, path := ledger(t)
	r.SetPublicationBatching(true)
	fl := makeSlot(t, r, l, DataUp, "acct")
	entered, release, locked := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	go func() {
		locked <- r.db.Update(func(tx *bolt.Tx) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	const count = 24
	type result struct {
		rs  []Reservation
		err error
	}
	results := make(chan result, count)
	reserve := func() { rs, err := r.Reserve(fl, []int{100}, false); results <- result{rs, err} }
	go reserve()
	deadline := time.Now().Add(5 * time.Second)
	// Let the drain take exactly one job before flooding the blocked writer.
	// This makes the backlog assertion independent of goroutine scheduling.
	for {
		r.publicationMu.Lock()
		started := r.publicationDraining && len(r.publicationPending) == 0
		r.publicationMu.Unlock()
		if started {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first publication did not enter the blocked transaction")
		}
		time.Sleep(time.Millisecond)
	}
	for range count - 1 {
		go reserve()
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		r.publicationMu.Lock()
		pending := len(r.publicationPending)
		r.publicationMu.Unlock()
		if pending >= count-1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("queued publication backlog did not form", pending)
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-results:
		t.Fatal("reservation returned before durable commit")
	default:
	}
	unblock()
	if err := <-locked; err != nil {
		t.Fatal(err)
	}
	ids := map[uint64]bool{}
	for range count {
		select {
		case got := <-results:
			if got.err != nil || len(got.rs) != 1 || ids[got.rs[0].ID] {
				t.Fatal("invalid durable reservation", got)
			}
			ids[got.rs[0].ID] = true
		case <-time.After(5 * time.Second):
			t.Fatal("publication group failed to drain")
		}
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	u, err := reopened.Usage(fl)
	if err != nil || u.Uncertain != count || u.Reserved != 0 || u.Bytes != count*100 {
		t.Fatal("reopened ledger lost physical charges", u, err)
	}
}
