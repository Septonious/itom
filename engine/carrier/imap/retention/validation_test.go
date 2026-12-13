package retention

import (
	"fmt"
	"testing"
)

// Full snapshots exercise IDs across slots and UID reuse across generations.
// Pending, mixed and complete paths deliberately carry identical byte charges.
func validationFixture(slots int, state string) Snapshot {
	s := Snapshot{
		Account: "fixture-account", Next: 1, LastGeneration: uint64(slots),
		Limits: Limits{Bytes: 1 << 30, Reserve: 1, Slots: slots, Records: slots * GenerationMessages},
	}
	for i := range slots {
		x := slot
		x.Generation = uint64(i + 1)
		x.Folder = fmt.Sprintf("fixture-%d", i)
		g := Generation{Slot: x}
		for j := range GenerationMessages {
			uid := uint32(j + 1)
			r := Record{ID: s.Next, Bytes: 4096}
			if state == "complete" || state == "mixed" && j%2 == 0 {
				r.UID, r.Terminal = uid, true
			}
			if state == "complete" || state == "mixed" && j%4 < 2 {
				r.ReceiptUID, r.Received = uid, true
			}
			g.Records = append(g.Records, r)
			s.Next++
		}
		s.Generations = append(s.Generations, g)
	}
	return s
}

func BenchmarkAuditRetentionValidation(b *testing.B) {
	for _, slots := range []int{1, 8, 64} {
		for _, state := range []string{"pending", "mixed", "complete"} {
			s := validationFixture(slots, state)
			b.Run(fmt.Sprintf("%d/%s", slots*GenerationMessages, state), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if err := validate(s); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// Record IDs must be unique across the account. UID provenance can be either a tag or a verified
// receipt. Conflicting references must fail even when the two sources differ.
func TestValidationEvidenceScopes(t *testing.T) {
	for _, left := range []int{1, 2, 3} {
		for _, right := range []int{1, 2, 3} {
			s := validationFixture(2, "pending")
			first := &s.Generations[0].Records[0]
			last := &s.Generations[0].Records[GenerationMessages-1]
			next := &s.Generations[1].Records[0]
			set := func(r *Record, mask int) {
				if mask&1 != 0 {
					r.Terminal, r.UID = true, ^uint32(0)
				}
				if mask&2 != 0 {
					r.Received, r.ReceiptUID = true, ^uint32(0)
				}
			}
			set(first, left)
			set(next, right)
			must(t, validate(s))
			set(last, right)
			if err := validate(s); err != ErrState {
				t.Fatalf("accepted same-generation UID, evidence %d and %d: %v", left, right, err)
			}
		}
	}

	s := validationFixture(2, "complete")
	must(t, validate(s))
	r := &s.Generations[1].Records[GenerationMessages-1]
	r.ReceiptUID++
	if err := validate(s); err != ErrState {
		t.Fatal("accepted conflicting evidence", err)
	}
	r.ReceiptUID = r.UID
	r.ID = s.Generations[0].Records[0].ID
	if err := validate(s); err != ErrState {
		t.Fatal("accepted duplicate account ID", err)
	}
}
