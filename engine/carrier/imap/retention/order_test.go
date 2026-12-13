package retention

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

// A generation can see evidence out of order. Generation records may also
// interleave in the account ID space. Neither permits a duplicate.
func TestValidationUnorderedIDs(t *testing.T) {
	s := validationFixture(3, "mixed")
	for i, g := range s.Generations {
		for j := range g.Records {
			g.Records[j].ID = 1 + uint64(j*3+i)
		}
	}
	must(t, validate(s))
	// Record IDs increase within each generation, but the last ID in
	// generation two also appears in the last record of generation three.
	s.Generations[1].Records[GenerationMessages-1].ID = s.Generations[2].Records[GenerationMessages-1].ID
	if validate(s) != ErrState {
		t.Fatal("accepted duplicate across ordered generations")
	}
}

func TestValidationEvidencePermutations(t *testing.T) {
	rng := rand.New(rand.NewPCG(131072, 7))
	for i := range 64 {
		s := validationFixture(3, "mixed")
		for _, g := range s.Generations {
			rng.Shuffle(len(g.Records), func(a, b int) { g.Records[a], g.Records[b] = g.Records[b], g.Records[a] })
		}
		before := clone(s)
		must(t, validate(s))
		if !reflect.DeepEqual(s, before) {
			t.Fatal("validator reordered evidence")
		}
		g := s.Generations[i%3]
		g.Records[0].Terminal, g.Records[0].UID = true, ^uint32(0)
		g.Records[0].Received, g.Records[0].ReceiptUID = false, 0
		g.Records[GenerationMessages-1].Terminal, g.Records[GenerationMessages-1].UID = false, 0
		g.Records[GenerationMessages-1].Received, g.Records[GenerationMessages-1].ReceiptUID = true, ^uint32(0)
		if validate(s) != ErrState {
			t.Fatal("duplicate receipt across shuffled evidence", i)
		}
	}
}

// Unresolved entries carry zero evidence. They must not reset the
// generation's duplicate check when the next receipt eventually arrives.
func TestValidationPendingGaps(t *testing.T) {
	s := validationFixture(1, "pending")
	r := s.Generations[0].Records
	r[0].ReceiptUID, r[0].Received = 9, true
	r[GenerationMessages-1].UID, r[GenerationMessages-1].Terminal = 9, true
	if validate(s) != ErrState {
		t.Fatal("duplicate across unresolved records")
	}
	r[GenerationMessages-1].UID = 3
	must(t, validate(s))
	r[0].UID, r[0].Terminal = 8, true
	if validate(s) != ErrState {
		t.Fatal("conflict not detected")
	}
}

// Keep ordinary ordered data separate from concurrent, sparse and
// reversed UID cases. Each snapshot remains valid.
func BenchmarkAuditValidationOrder(b *testing.B) {
	for _, name := range []string{"interleave", "sparse", "backwards", "interleaved-sparse-reversed"} {
		s := validationFixture(64, "complete")
		for i, g := range s.Generations {
			for j := range g.Records {
				r := &g.Records[j]
				if name == "interleave" || name == "interleaved-sparse-reversed" {
					r.ID = uint64(len(s.Generations)*j + i + 1)
				}
				if name == "sparse" || name == "interleaved-sparse-reversed" {
					r.ID *= 65536
				}
				if name == "backwards" || name == "interleaved-sparse-reversed" {
					r.UID = GenerationMessages + 1 - r.UID
					r.ReceiptUID = r.UID
				}
				s.Next = max(s.Next, r.ID+1)
			}
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := validate(s); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
