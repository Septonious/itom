package retention

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

var lim = Limits{Bytes: 64 << 20, Reserve: 512 << 10, Slots: 4, Records: 512}
var slot = Slot{Folder: "fixture-1", Session: "fixture-session", Direction: "up", Generation: 1, Validity: 42}

func noop(Snapshot) error { return nil }
func must(t testing.TB, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func reject(t testing.TB, e error) {
	t.Helper()
	if e == nil {
		t.Fatal("unexpected success")
	}
}
func open(t testing.TB, limits Limits) *Ledger {
	t.Helper()
	l, e := New("fixture-account", limits, noop)
	must(t, e)
	must(t, l.Open(slot))
	return l
}
func reserve(t testing.TB, l *Ledger, s Slot, b uint64, control bool) uint64 {
	t.Helper()
	id, e := l.Reserve(s, b, control)
	must(t, e)
	return id
}
func complete(t testing.TB, l *Ledger, s Slot, omitLast bool) []uint64 {
	t.Helper()
	var ids []uint64
	for i := 0; i < GenerationMessages; i++ {
		id := reserve(t, l, s, 1000, false)
		ids = append(ids, id)
		must(t, l.Receive(s, id, uint32(i+1)))
		if !omitLast || i != GenerationMessages-1 {
			must(t, l.Confirm(s, id, uint32(i+1)))
		}
	}
	must(t, l.Retire(s))
	return ids
}
func TestRetentionReceiptBeforeTerminalAndAmbiguity(t *testing.T) {
	l := open(t, lim)
	ids := complete(t, l, slot, true)
	_, e := l.Eligible(slot)
	reject(t, e)
	s := l.Snapshot()
	restored, e := Restore(s, s.Account, s.Limits, noop)
	must(t, e)
	_, e = restored.Eligible(slot)
	reject(t, e)
	next := slot
	next.Generation++
	next.Folder = "fixture-2"
	must(t, restored.Open(next))
	must(t, restored.Confirm(slot, ids[len(ids)-1], GenerationMessages))
	c, e := restored.Eligible(slot)
	must(t, e)
	if c.Bytes != 128000 || len(c.UIDs) != 128 {
		t.Fatalf("bad collection %+v", c)
	}
}
func TestRetentionAllCollectionProofsRequired(t *testing.T) {
	l := open(t, lim)
	complete(t, l, slot, false)
	c, e := l.Eligible(slot)
	must(t, e)
	good := EmptyAudit{c, slot.Validity, 0, true}
	cases := map[string]func(*EmptyAudit){"tag": func(a *EmptyAudit) { a.TagsOK = false }, "validity": func(a *EmptyAudit) { a.ObservedValidity++ }, "nonempty": func(a *EmptyAudit) { a.Remaining = 1 }, "bytes": func(a *EmptyAudit) { a.Collection.Bytes-- }, "UID": func(a *EmptyAudit) { a.Collection.UIDs[0]++ }, "missing UID": func(a *EmptyAudit) { a.Collection.UIDs = a.Collection.UIDs[:127] }, "wrong account": func(a *EmptyAudit) { a.Collection.Account = "other" }, "wrong owner": func(a *EmptyAudit) { a.Collection.Slot.Session = "other" }}
	before := l.Snapshot()
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			a := good
			a.Collection.UIDs = append([]uint32(nil), good.Collection.UIDs...)
			change(&a)
			reject(t, l.Release(a))
			if !reflect.DeepEqual(before, l.Snapshot()) {
				t.Fatal("invalid proof modified state")
			}
		})
	}
	reuse := slot
	reuse.Generation++
	reject(t, l.Open(reuse))
	must(t, l.Release(good))
	reject(t, l.Release(good))
	reject(t, l.Open(slot))
	must(t, l.Open(reuse))
	reject(t, l.Release(good))
	if len(l.Snapshot().Generations) != 1 {
		t.Fatal("stale audit changed new owner")
	}
}
func TestRetentionCapacityAndReserve(t *testing.T) {
	l := open(t, lim)
	reserve(t, l, slot, lim.Bytes-lim.Reserve, false)
	_, e := l.Reserve(slot, 1, false)
	if !errors.Is(e, ErrCapacity) {
		t.Fatal(e)
	}
	reserve(t, l, slot, lim.Reserve, true)
	_, e = l.Reserve(slot, 1, true)
	if !errors.Is(e, ErrCapacity) {
		t.Fatal(e)
	}
	s := l.Snapshot()
	r, e := Restore(s, s.Account, s.Limits, noop)
	must(t, e)
	_, e = r.Reserve(slot, 1, true)
	if !errors.Is(e, ErrCapacity) {
		t.Fatal("restart refunded unverified storage", e)
	}
}
func TestRetentionCrossRecordUIDConflict(t *testing.T) {
	l := open(t, lim)
	a := reserve(t, l, slot, 1, false)
	b := reserve(t, l, slot, 1, false)
	must(t, l.Receive(slot, a, 9))
	reject(t, l.Confirm(slot, b, 9))
	must(t, l.Confirm(slot, b, 10))
	reject(t, l.Receive(slot, a, 10))
	reject(t, l.Confirm(slot, a, 8))
	must(t, l.Confirm(slot, a, 9))
	must(t, l.Receive(slot, a, 9))
	reject(t, l.Retire(slot))
	_, e := l.Eligible(slot)
	reject(t, e)
}
func TestRetentionPersistenceFailureFences(t *testing.T) {
	var durable Snapshot
	var fail bool
	diskErr := errors.New("uncertain fsync")
	persist := func(s Snapshot) error {
		durable = clone(s)
		if fail {
			return diskErr
		}
		return nil
	}
	l, e := New("fixture-account", lim, persist)
	must(t, e)
	must(t, l.Open(slot))
	fail = true
	id, e := l.Reserve(slot, 123, false)
	if id != 0 || !errors.Is(e, diskErr) {
		t.Fatal(id, e)
	}
	fail = false
	_, e = l.Reserve(slot, 1, false)
	reject(t, e)
	_, e = l.Eligible(slot)
	reject(t, e)
	restored, e := Restore(durable, durable.Account, lim, persist)
	must(t, e)
	if got := restored.Snapshot().Generations[0].Records; len(got) != 1 || got[0].Bytes != 123 || got[0].Terminal {
		t.Fatal(got)
	}
	if reserve(t, restored, slot, 1, false) != 2 {
		t.Fatal("reservation id reused")
	}
}
func TestRetentionMetadataBoundsAndSnapshotIsolation(t *testing.T) {
	l := open(t, lim)
	for i := 2; i <= 4; i++ {
		s := slot
		s.Generation = uint64(i)
		s.Folder = fmt.Sprint(i)
		must(t, l.Open(s))
	}
	s := slot
	s.Generation = 5
	s.Folder = "5"
	if !errors.Is(l.Open(s), ErrCapacity) {
		t.Fatal("slot limit not enforced")
	}
	id := reserve(t, l, slot, 1, false)
	snap := l.Snapshot()
	snap.Generations[0].Records[0].Bytes = 0
	must(t, l.Confirm(slot, id, 1))
	reject(t, validate(snap))
	if l.Snapshot().Generations[0].Records[0].Bytes != 1 {
		t.Fatal("snapshot aliases state")
	}
}
func TestRetentionRestoreRejectsInvalidState(t *testing.T) {
	l := open(t, lim)
	reserve(t, l, slot, 100, false)
	base := l.Snapshot()
	cases := map[string]func(*Snapshot){"account": func(s *Snapshot) { s.Account = "wrong" }, "next": func(s *Snapshot) { s.Next = 1 }, "generation": func(s *Snapshot) { s.LastGeneration = 0 }, "retired": func(s *Snapshot) { s.Generations[0].Retired = true }, "UID": func(s *Snapshot) { s.Generations[0].Records[0].UID = 1 }, "receipt": func(s *Snapshot) { s.Generations[0].Records[0].Received = true }, "duplicate": func(s *Snapshot) { s.Generations = append(s.Generations, s.Generations[0]) }, "capacity": func(s *Snapshot) { s.Generations[0].Records[0].Bytes = lim.Bytes }}
	for n, f := range cases {
		t.Run(n, func(t *testing.T) { s := clone(base); f(&s); _, e := Restore(s, base.Account, lim, noop); reject(t, e) })
	}
}
func TestRetentionConcurrentCapacity(t *testing.T) {
	limits := Limits{Bytes: 100, Reserve: 20, Slots: 1, Records: 128}
	l := open(t, limits)
	var wg sync.WaitGroup
	ids := make(chan uint64, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, e := l.Reserve(slot, 1, false)
			if e == nil {
				ids <- id
			} else if !errors.Is(e, ErrCapacity) {
				t.Errorf("unexpected %v", e)
			}
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[uint64]bool{}
	for id := range ids {
		if seen[id] {
			t.Errorf("duplicate %d", id)
		}
		seen[id] = true
	}
	if len(seen) != 80 {
		t.Fatal(len(seen))
	}
	reserve(t, l, slot, 20, true)
}

// Invalid evidence must never alter any confirmed state, even in arbitrary
// combinations of audit fields. Fuzz runs are limited to the local state model.
func FuzzRetentionAudit(f *testing.F) {
	f.Add(uint32(42), uint32(0), true, uint32(1), uint64(128000))
	f.Add(uint32(43), uint32(0), true, uint32(1), uint64(128000))
	initial := open(f, lim)
	complete(f, initial, slot, false)
	snapshot := initial.Snapshot()
	f.Fuzz(func(t *testing.T, v, n uint32, tags bool, uid uint32, b uint64) {
		l, err := Restore(snapshot, snapshot.Account, snapshot.Limits, noop)
		must(t, err)
		c, e := l.Eligible(slot)
		must(t, e)
		c.UIDs[0] = uid
		c.Bytes = b
		a := EmptyAudit{c, v, n, tags}
		before := l.Snapshot()
		e = l.Release(a)
		valid := v == 42 && n == 0 && tags && uid == 1 && b == 128000
		if (e == nil) != valid {
			t.Fatalf("valid=%t err=%v", valid, e)
		}
		if !valid && !reflect.DeepEqual(before, l.Snapshot()) {
			t.Fatal("invalid audit mutated ledger")
		}
	})
}

func TestRetentionDedicatedFolderOnly(t *testing.T) {
	l, e := New("fixture-account", lim, noop)
	must(t, e)
	s := slot
	s.Folder = "InBoX"
	reject(t, l.Open(s))
	s = slot
	s.Folder = ""
	reject(t, l.Open(s))
	must(t, l.Open(slot))
}

func TestDuplicateProgressNeedsNoDurableWrite(t *testing.T) {
	writes := 0
	l, err := New("fixture-account", lim, func(Snapshot) error { writes++; return nil })
	must(t, err)
	must(t, l.Open(slot))
	id := reserve(t, l, slot, 10, false)
	must(t, l.Receive(slot, id, 17))
	before := writes
	must(t, l.Receive(slot, id, 17))
	reject(t, l.Receive(slot, id, 18))
	if writes != before {
		t.Fatal("same receipt persisted twice")
	}
	must(t, l.Confirm(slot, id, 17))
	if writes != before+1 {
		t.Fatal("distinct terminal proof missing")
	}
	must(t, l.Confirm(slot, id, 17))
	reject(t, l.Confirm(slot, id, 18))
	if writes != before+1 {
		t.Fatal("same terminal proof persisted twice")
	}
	l.mu.Lock()
	l.fenced = true
	l.mu.Unlock()
	reject(t, l.Confirm(slot, id, 17))
	reject(t, l.Receive(slot, id, 17))
}
