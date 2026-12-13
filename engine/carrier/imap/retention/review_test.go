package retention

import (
	"errors"
	"reflect"
	"testing"
)

func inventory(ids ...uint32) func(Slot) ([]uint32, error) {
	return func(Slot) ([]uint32, error) { return ids, nil }
}

func TestReviewIndependentEvidence(t *testing.T) {
	l := open(t, lim)
	reserve(t, l, slot, 13, false)
	onlyTag := reserve(t, l, slot, 17, false)
	onlyReceipt := reserve(t, l, slot, 19, true)
	both := reserve(t, l, slot, 23, false)
	must(t, l.Confirm(slot, onlyTag, 7))
	must(t, l.Receive(slot, onlyReceipt, 10))
	must(t, l.Receive(slot, both, 12))
	must(t, l.Confirm(slot, both, 12))
	before := l.Snapshot()
	got, err := l.Review("fixture-account", slot, inventory(10, 12, 16, 19))
	must(t, err)
	want := Review{
		Reserved: Charge{1, 13}, Tagged: Charge{1, 17}, Received: Charge{1, 19}, Both: Charge{1, 23},
		Missing: Charge{1, 17}, Unmatched: 2, Visible: 4,
	}
	if got != want || !reflect.DeepEqual(before, l.Snapshot()) {
		t.Fatal("state or evidence mismatch", got)
	}
	got, err = l.Review("fixture-account", slot, inventory(7, 10, 12))
	must(t, err)
	if got.Missing != (Charge{}) || got.Unmatched != 0 || got.Reserved.Bytes != 13 {
		t.Fatal("lost unknown debt", got)
	}
}

func TestReviewChecksOwnershipBeforeIO(t *testing.T) {
	l := open(t, lim)
	wrong := slot
	wrong.Validity++
	never := func(Slot) ([]uint32, error) { t.Fatal("unexpected inventory read"); return nil, nil }
	for _, v := range []struct {
		name     string
		location Slot
	}{{"other", slot}, {"fixture-account", wrong}} {
		if got, err := l.Review(v.name, v.location, never); err != ErrEvidence || got != (Review{}) {
			t.Fatal(got, err)
		}
	}
	for _, ids := range [][]uint32{{0}, {3, 3}, {4, 3}, make([]uint32, GenerationMessages+1)} {
		if got, err := l.Review("fixture-account", slot, inventory(ids...)); err != ErrEvidence || got != (Review{}) {
			t.Fatal(got, err)
		}
	}
	if _, err := l.Review("fixture-account", slot, nil); err != ErrEvidence {
		t.Fatal("nil read", err)
	}
	failed := errors.New("inventory interrupted")
	got, err := l.Review("fixture-account", slot, func(Slot) ([]uint32, error) { return []uint32{1}, failed })
	if got != (Review{}) || !errors.Is(err, failed) {
		t.Fatal(got, err)
	}
}

func TestReviewRechecksAfterIO(t *testing.T) {
	for _, change := range []string{"reserve", "tag", "receipt", "fence"} {
		t.Run(change, func(t *testing.T) {
			l := open(t, lim)
			id := reserve(t, l, slot, 73, false)
			// The callback re-enters the ledger. It cannot run under the lock.
			got, err := l.Review("fixture-account", slot, func(active Slot) ([]uint32, error) {
				if active != slot {
					t.Fatal("wrong inventory request")
				}
				switch change {
				case "reserve":
					reserve(t, l, slot, 1, false)
				case "tag":
					must(t, l.Confirm(slot, id, 1))
				case "receipt":
					must(t, l.Receive(slot, id, 1))
				case "fence":
					l.mu.Lock()
					l.fenced = true
					l.mu.Unlock()
				}
				return []uint32{1}, nil
			})
			if got != (Review{}) || err == nil {
				t.Fatal("stale comparison escaped", got, err)
			}
		})
	}
}

func TestReviewFullGeneration(t *testing.T) {
	l := open(t, lim)
	complete(t, l, slot, true)
	ids := make([]uint32, GenerationMessages)
	for i := range ids {
		ids[i] = uint32(i + 1)
	}
	got, err := l.Review("fixture-account", slot, inventory(ids...))
	must(t, err)
	if got.Both.Records != 127 || got.Received.Records != 1 || got.Unmatched != 0 || got.Missing.Records != 0 {
		t.Fatal(got)
	}
	if _, err = l.Eligible(slot); err == nil {
		t.Fatal("inventory replaced missing tagged response")
	}
}
