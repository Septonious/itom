package retention

import (
	"fmt"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

// Reuse UID values across slots, with receipt and tag already committed.
// Rotate through every ID so the benchmark cannot rely on one hot position.
func BenchmarkEvidenceReplay(b *testing.B) {
	for _, slots := range []int{1, 8, 64} {
		s := validationFixture(slots, "complete")
		for i := range s.Generations {
			s.Generations[i].Retired = true
		}
		b.Run(fmt.Sprint(slots*GenerationMessages), func(b *testing.B) {
			l, err := Restore(s, s.Account, s.Limits, func(Snapshot) error { b.Fatal("unexpected persistence"); return nil })
			must(b, err)
			b.ReportAllocs()
			pos := 0
			for b.Loop() {
				g := &s.Generations[(pos/GenerationMessages)%slots]
				r := &g.Records[pos%GenerationMessages]
				if err := l.Receive(g.Slot, r.ID, r.ReceiptUID); err != nil {
					b.Fatal(err)
				}
				if err := l.Confirm(g.Slot, r.ID, r.UID); err != nil {
					b.Fatal(err)
				}
				pos = (pos + 4051) % (slots * GenerationMessages) // Odd stride visits every slot.
			}
			if !reflect.DeepEqual(l.Snapshot(), s) {
				b.Fatal("replay changed snapshot")
			}
		})
	}
}

func TestRetentionReplayPermuted(t *testing.T) {
	s := validationFixture(3, "complete")
	for i, g := range s.Generations {
		for j := range g.Records {
			g.Records[j].ID = uint64(j*3 + i + 1)
		}
		if i != 1 {
			slices.Reverse(g.Records)
		}
		s.Generations[i].Retired = true
	}
	l, err := Restore(s, s.Account, s.Limits, func(Snapshot) error { t.Fatal("unexpected persistence"); return nil })
	must(t, err)
	for i, g := range s.Generations {
		must(t, l.Retire(g.Slot))
		for _, r := range g.Records {
			for _, apply := range []func(Slot, uint64, uint32) error{l.Confirm, l.Receive} {
				must(t, apply(g.Slot, r.ID, r.UID))
				stale := g.Slot
				stale.Validity++
				if apply(stale, r.ID, r.UID) != ErrEvidence || apply(s.Generations[(i+1)%3].Slot, r.ID, r.UID) != ErrEvidence ||
					apply(g.Slot, r.ID, 0) != ErrEvidence || apply(g.Slot, r.ID, r.UID+1) != ErrEvidence {
					t.Fatal("invalid replay", i, r)
				}
			}
		}
	}
	if !reflect.DeepEqual(l.Snapshot(), s) {
		t.Fatal("replay mutated state")
	}
}

func TestRetentionConcurrentProofReplay(t *testing.T) {
	var saved atomic.Int32
	s := open(t, lim).Snapshot()
	l, err := Restore(s, s.Account, lim, func(Snapshot) error { saved.Add(1); return nil })
	must(t, err)
	id := reserve(t, l, slot, 13, false)
	other := reserve(t, l, slot, 14, true)
	var workers sync.WaitGroup
	for i := range 32 {
		workers.Go(func() {
			apply := l.Confirm
			if i%2 == 1 {
				apply = l.Receive
			}
			if err := apply(slot, id, 17); err != nil {
				t.Error(err)
			}
			if err := apply(slot, other, 17); err != ErrEvidence {
				t.Error("shared UID", err)
			}
		})
	}
	workers.Wait()
	recs := l.Snapshot().Generations[0].Records
	if saved.Load() != 4 || !recs[0].Received || !recs[0].Terminal || recs[1].Received || recs[1].Terminal {
		t.Fatal("wrong proof count", saved.Load(), recs)
	}
}

func TestRetentionReplayAfterFailedCommit(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		s := validationFixture(1, "complete")
		g := &s.Generations[0]
		r := &g.Records[0]
		if terminal {
			r.Terminal = false
			r.UID = 0
		} else {
			r.Received = false
			r.ReceiptUID = 0
		}
		var image Snapshot
		saves := 0
		l, err := Restore(s, s.Account, s.Limits, func(candidate Snapshot) error {
			saves++
			image = clone(candidate)
			return ErrState
		})
		must(t, err)
		apply := l.Receive
		if terminal {
			apply = l.Confirm
		}
		// The incomplete record has one independent proof. A different UID
		// must be rejected even when no other record currently uses it.
		if apply(g.Slot, r.ID, 999) != ErrEvidence || saves != 0 {
			t.Fatal("contradictory proof")
		}
		reject(t, apply(g.Slot, r.ID, 1))
		if saves != 1 || !reflect.DeepEqual(l.Snapshot(), s) {
			t.Fatal("uncertain state was published")
		}
		if l.Receive(g.Slot, 2, 2) != ErrState || l.Confirm(g.Slot, 2, 2) != ErrState || l.Retire(g.Slot) != ErrState {
			t.Fatal("replay bypassed fence")
		}
		restored, err := Restore(image, s.Account, s.Limits, func(Snapshot) error { t.Fatal("replayed durable state"); return nil })
		must(t, err)
		must(t, restored.Confirm(g.Slot, r.ID, 1))
		must(t, restored.Receive(g.Slot, r.ID, 1))
	}
}
