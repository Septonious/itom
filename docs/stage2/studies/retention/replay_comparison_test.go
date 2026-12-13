package retention

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

// Use only the historical API. Commit order, failed attempts, duplicate
// decisions and every saved image contribute to the cross-build digest.
func TestEvidenceComparison(t *testing.T) {
	digest := sha256.New()
	encoder := json.NewEncoder(digest)
	fault := errors.New("simulated uncertain save")
	var writes, failures, conflicts, unchanged int
	for seed := range 8 {
		rng := rand.New(rand.NewPCG(uint64(seed+1), 331))
		disk := validationFixture(3, "mixed")
		disk.Generations[1].Slot.Direction = "down"
		for _, g := range disk.Generations {
			rng.Shuffle(len(g.Records), func(i, j int) { g.Records[i], g.Records[j] = g.Records[j], g.Records[i] })
		}
		save := func(candidate Snapshot) error {
			writes++
			must(t, encoder.Encode(candidate))
			// Alternate ambiguous errors before and after the simulated durable write.
			if writes%41 == 0 {
				return fault
			}
			disk = clone(candidate)
			if writes%37 == 0 {
				return fault
			}
			return nil
		}
		open := func() *Ledger {
			l, err := Restore(disk, disk.Account, disk.Limits, save)
			must(t, err)
			return l
		}
		l := open()
		for step := range 512 {
			gen := rng.IntN(len(disk.Generations))
			g := disk.Generations[gen]
			target := g.Slot
			id := g.Records[rng.IntN(len(g.Records))].ID
			uid := uint32((id-1)%GenerationMessages + 1)
			switch rng.IntN(10) {
			case 0:
				target.Validity++
			case 1:
				uid = 0
			case 2:
				uid = uid%GenerationMessages + 1
			case 3:
				id += GenerationMessages
			case 4:
				uid += GenerationMessages
			}
			apply := l.Confirm
			tag := rng.IntN(2) == 0
			if !tag {
				apply = l.Receive
			}
			before := writes
			err := apply(target, id, uid)
			fmt.Fprintln(digest, seed, step, gen, tag, id, uid, err, writes)
			switch {
			case errors.Is(err, fault):
				failures++
				if l.Confirm(target, id, uid) != ErrState || l.Receive(target, id, uid) != ErrState {
					t.Fatal("owner not fenced")
				}
				l = open()
			case err == ErrEvidence:
				conflicts++
				if writes != before {
					t.Fatal("rejection persisted")
				}
			case err != nil:
				t.Fatal(err)
			case before == writes:
				unchanged++
			}
			if step%31 == 0 {
				if !reflect.DeepEqual(l.Snapshot(), disk) {
					t.Fatal("disk mismatch")
				}
				must(t, encoder.Encode(disk))
				l = open()
			}
		}
		if !reflect.DeepEqual(l.Snapshot(), disk) {
			t.Fatal("terminal mismatch")
		}
		must(t, encoder.Encode(disk))
	}
	if failures == 0 || conflicts == 0 || unchanged == 0 {
		t.Fatal("empty category")
	}
	t.Logf("REPLAY steps=4096 writes=%d ambiguous=%d rejected=%d unchanged=%d digest=%x", writes, failures, conflicts, unchanged, digest.Sum(nil))
}
