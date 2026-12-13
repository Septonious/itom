package retention

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func crashPeerSlot() Slot {
	return Slot{Folder: "fixture-2", Session: "second", Direction: "down", Generation: 2, Validity: 71}
}

// crashState is an independent model. Keep a second generation with
// unresolved debt throughout rotation of the first. In particular, an
// authenticated receipt alone is not evidence of a successful writer tag.
func crashState(step int) Snapshot {
	old := Generation{Slot: slot, Retired: step >= 3}
	for i := 1; i < GenerationMessages; i++ {
		uid := uint32(i)
		old.Records = append(old.Records, Record{ID: uint64(i), Bytes: 1000, UID: uid, ReceiptUID: uid, Terminal: true, Received: true})
	}
	other := crashPeerSlot()
	debt := Generation{Slot: other, Records: []Record{{ID: GenerationMessages, Bytes: 211, Control: true}}}
	s := Snapshot{Account: "fixture-account", Limits: lim, Next: GenerationMessages + 1, LastGeneration: 2}
	if step >= 1 {
		r := Record{ID: s.Next, Bytes: 2000}
		if step >= 2 {
			r.Received, r.ReceiptUID = true, GenerationMessages
		}
		if step >= 4 {
			r.Terminal, r.UID = true, GenerationMessages
		}
		old.Records = append(old.Records, r)
		s.Next++
	}
	s.Generations = []Generation{old, debt}
	if step >= 5 {
		s.Generations = []Generation{debt}
	}
	if step >= 6 {
		next := slot
		next.Generation, next.Validity = 3, 88
		s.LastGeneration = 3
		s.Generations = append(s.Generations, Generation{Slot: next})
	}
	return s
}

func crashMutation(t *testing.T, l *Ledger, step int) {
	const id = GenerationMessages + 1
	switch step {
	case 1:
		if reserve(t, l, slot, 2000, false) != id {
			t.Fatal("incorrect id")
		}
	case 2:
		must(t, l.Receive(slot, id, GenerationMessages))
	case 3:
		must(t, l.Retire(slot))
	case 4:
		must(t, l.Confirm(slot, id, GenerationMessages))
	case 5:
		proof, err := l.Eligible(slot)
		must(t, err)
		must(t, l.Release(EmptyAudit{Collection: proof, ObservedValidity: slot.Validity, TagsOK: true}))
	case 6:
		next := slot
		next.Generation, next.Validity = 3, 88
		must(t, l.Open(next))
	default:
		t.Fatal("invalid step", step)
	}
}

// The parent supplies a private temporary working directory. Exit before
// the transaction or just after its durable return, while Ledger.update
// still holds the lock. Neither path can publish an in-memory result.
func crashChild(t *testing.T, boundary string) {
	step, err := strconv.Atoi(boundary)
	must(t, err)
	store, err := OpenDiskStore("fixture.db", "fixture-account", lim, false, time.Second)
	must(t, err)
	l := store.Ledger()
	after := step > 0
	save := l.persist
	l.persist = func(s Snapshot) error {
		if after {
			if err := save(s); err != nil {
				return err
			}
		}
		os.Exit(73)
		return nil
	}
	if step < 0 {
		step = -step
	}
	crashMutation(t, l, step)
	t.Fatal("mutation returned without process exit")
}

func TestDiskStoreProcessBoundaries(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" && os.Args[3] == "ledger-boundary" {
		crashChild(t, os.Args[4])
		return
	}
	binary, err := os.Executable()
	must(t, err)
	for _, version := range []int{1, 2} {
		for step := 1; step <= 6; step++ {
			if testing.Short() && (version != 2 || step != 5) {
				continue
			}
			for _, sign := range []int{-1, 1} {
				t.Run(fmt.Sprintf("v%d/transition%+d", version, sign*step), func(t *testing.T) {
					dir := t.TempDir()
					path := filepath.Join(dir, "fixture.db")
					original := crashState(step - 1)
					raw, err := encodeSnapshot(original)
					must(t, err)
					if version == 1 {
						raw, err = json.Marshal(envelope{1, original})
						must(t, err)
					}
					writeRawSnapshot(t, path, raw)
					ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, binary, "-test.run=^TestDiskStoreProcessBoundaries$", "--", "ledger-boundary", strconv.Itoa(sign*step))
					cmd.Dir = dir
					cmd.Env = append(os.Environ(), "GORACE=atexit_sleep_ms=0")
					out, err := cmd.CombinedOutput()
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() != 73 {
						t.Fatalf("unexpected child result %v %s", err, out)
					}
					expected := original
					if sign > 0 {
						expected = crashState(step)
						raw, err = encodeSnapshot(expected)
						must(t, err)
					}
					if !bytes.Equal(readRawSnapshot(t, path), raw) {
						t.Fatal("unexpected snapshot or schema")
					}
					store, err := OpenDiskStore(path, expected.Account, lim, false, time.Second)
					must(t, err)
					defer func() { must(t, store.Close()) }()
					l := store.Ledger()
					if !reflect.DeepEqual(l.Snapshot(), expected) {
						t.Fatal("restart changed state")
					}
					other := crashPeerSlot()
					review, err := l.Review(expected.Account, other, func(Slot) ([]uint32, error) { return []uint32{17}, nil })
					must(t, err)
					if review.Reserved != (Charge{Records: 1, Bytes: 211}) || review.Unmatched != 1 {
						t.Fatal("changed unrelated charge", review)
					}
					// Replay the uncommitted transition. A committed transition
					// must already be visible, including the new generation.
					if sign < 0 {
						crashMutation(t, l, step)
					}
					if !reflect.DeepEqual(l.Snapshot(), crashState(step)) {
						t.Fatal("retry diverged")
					}
					if _, err := l.Eligible(slot); (step == 4 && err != nil) || (step != 4 && err != ErrEvidence) {
						t.Fatal("wrong ownership proof", err)
					}
					if reserve(t, l, other, 1, false) != GenerationMessages+2 {
						t.Fatal("sequence lost")
					}
				})
			}
		}
	}
}
