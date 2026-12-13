package retention

import (
	"errors"
	"math"
	"math/rand"
	"reflect"
	"testing"
)

func oppositeSlot() Slot {
	other := slot
	other.Folder, other.Direction, other.Generation = "fixture-2", "down", 2
	return other
}

func TestRetentionCheckReserveConcurrent(t *testing.T) {
	l := open(t, Limits{Bytes: 2, Reserve: 1, Slots: 2, Records: 128})
	other := oppositeSlot()
	must(t, l.Open(other))
	// Both directions see the last DATA byte before anyone tries to claim it.
	const writers = 32
	ready := make(chan error, writers)
	start := make(chan struct{})
	done := make(chan error, writers)
	for i := range writers {
		s := []Slot{slot, other}[i%2]
		go func() {
			ready <- l.CheckReserve(s, 1, false)
			<-start
			id, err := l.Reserve(s, 1, false)
			if (err == nil && id != 1) || (err != nil && id != 0) {
				err = ErrState
			}
			done <- err
		}()
	}
	var failed bool
	for range writers {
		if <-ready != nil {
			failed = true
		}
	}
	close(start)
	winners := 0
	for range writers {
		switch err := <-done; err {
		case nil:
			winners++
		case ErrCapacity:
		default:
			t.Errorf("unexpected result %v", err)
		}
	}
	if failed || winners != 1 {
		t.Fatal(failed, winners)
	}
	must(t, l.CheckReserve(other, 1, true))
	if reserve(t, l, other, 1, true) != 2 || l.CheckReserve(slot, 1, true) != ErrCapacity {
		t.Fatal("control byte not shared")
	}
}

func TestRetentionCheckReserveRelease(t *testing.T) {
	l := open(t, Limits{Bytes: 130000, Reserve: 1000, Slots: 2, Records: 129})
	complete(t, l, slot, false)
	other := oppositeSlot()
	must(t, l.Open(other))
	if l.CheckReserve(slot, 1, true) != ErrState || l.CheckReserve(other, 1001, false) != ErrCapacity {
		t.Fatal("retired generation still charged")
	}
	must(t, l.CheckReserve(other, 1000, false))
	reserve(t, l, other, 1000, false)
	c, err := l.Eligible(slot)
	must(t, err)
	a := EmptyAudit{Collection: c, ObservedValidity: slot.Validity, TagsOK: true}
	a.Collection.Account = "foreign"
	if l.Release(a) != ErrEvidence || l.CheckReserve(other, 1, true) != ErrCapacity {
		t.Fatal("record limit lost after invalid release")
	}
	a.Collection.Account = c.Account
	must(t, l.Release(a))
	if l.CheckReserve(slot, 1, false) != ErrEvidence {
		t.Fatal("stale generation")
	}
	must(t, l.CheckReserve(other, 128000, false))
	reserve(t, l, other, 128000, false)
	reserve(t, l, other, 1000, true)
}

func TestRetentionCheckReserveAmbiguous(t *testing.T) {
	s := open(t, lim).Snapshot()
	var disk Snapshot
	fault := errors.New("failure after write")
	l, err := Restore(s, s.Account, lim, func(candidate Snapshot) error { disk = clone(candidate); return fault })
	must(t, err)
	must(t, l.CheckReserve(slot, lim.Bytes, true))
	if disk.Next != 0 {
		t.Fatal("check persisted")
	}
	if id, err := l.Reserve(slot, lim.Bytes, true); id != 0 || !errors.Is(err, fault) {
		t.Fatal(id, err)
	}
	if !reflect.DeepEqual(s, l.Snapshot()) || l.CheckReserve(slot, 1, true) != ErrState {
		t.Fatal("uncertain owner not fenced")
	}
	if id, err := l.Reserve(slot, 1, true); id != 0 || err != ErrState {
		t.Fatal(id, err)
	}
	l, err = Restore(disk, s.Account, lim, noop)
	must(t, err)
	if l.CheckReserve(slot, 1, true) != ErrCapacity || l.CheckReserve(slot, 1, false) != ErrCapacity {
		t.Fatal("unknown charge refunded")
	}
}

func TestRetentionCheckReserveLimits(t *testing.T) {
	l := open(t, Limits{Bytes: math.MaxUint64, Reserve: 1, Slots: 1, Records: 128})
	reserve(t, l, slot, 2, true)
	if l.CheckReserve(slot, math.MaxUint64-1, false) != ErrCapacity {
		t.Fatal("total byte overflow")
	}
	must(t, l.CheckReserve(slot, math.MaxUint64-2, false))
	s := l.Snapshot()
	s.Next = math.MaxUint64
	l, err := Restore(s, s.Account, s.Limits, noop)
	must(t, err)
	if l.CheckReserve(slot, 1, false) != ErrState {
		t.Fatal("exhausted IDs")
	}
}

// Build and validate the entire next snapshot as in the original implementation.
// This oracle never consults the cached capacity or the new admission predicate.
func TestRetentionCheckReserveDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for round := 0; round < 12; round++ {
		limits := Limits{Bytes: uint64(1 + rng.Intn(2400)), Slots: 2, Records: 128 + rng.Intn(64)}
		limits.Reserve = uint64(rng.Intn(int(limits.Bytes)))
		l := open(t, limits)
		other := oppositeSlot()
		must(t, l.Open(other))
		expected := l.Snapshot()
		saves := 0
		persist := func(Snapshot) error { saves++; return nil }
		l, err := Restore(expected, expected.Account, limits, persist)
		must(t, err)
		for step := 0; step < 240; step++ {
			if step%31 == 0 {
				l, err = Restore(l.Snapshot(), expected.Account, limits, persist)
				must(t, err)
			}
			target := slot
			if rng.Intn(2) == 0 {
				target = other
			}
			if rng.Intn(17) == 0 {
				target.Validity++
			}
			control := rng.Intn(4) == 0
			size := uint64(rng.Intn(2 + round*2))
			if rng.Intn(20) == 0 {
				size = math.MaxUint64
			}
			next := clone(expected)
			var wantID uint64
			g, want := find(&next, target)
			if want == nil {
				if g.Retired || len(g.Records) >= GenerationMessages || size == 0 || next.Next == math.MaxUint64 {
					want = ErrState
				} else {
					g.Records = append(g.Records, Record{ID: next.Next, Bytes: size, Control: control})
					next.Next++
					want = validate(next)
					if want == nil {
						wantID = expected.Next
					}
				}
			}
			before := saves
			if err := l.CheckReserve(target, size, control); err != want || saves != before {
				t.Fatalf("round %d step %d check %v want %v", round, step, err, want)
			}
			id, err := l.Reserve(target, size, control)
			if want == nil {
				expected = next
				before++
			}
			if id != wantID || err != want || saves != before || !reflect.DeepEqual(l.Snapshot(), expected) {
				t.Fatalf("round %d step %d got %d %v want %d %v", round, step, id, err, wantID, want)
			}
		}
	}
}
