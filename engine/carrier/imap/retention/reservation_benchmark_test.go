package retention

import (
	"fmt"
	"reflect"
	"testing"
)

// Use only the historical API so the same benchmark runs unchanged on
// earlier ledgers. Leave a record slot free to exercise account-wide limits.
func BenchmarkReservationLimit(b *testing.B) {
	for _, slots := range []int{1, 8, 64} {
		s := validationFixture(slots, "mixed")
		last := &s.Generations[slots-1]
		last.Records = last.Records[:GenerationMessages-1]
		s.Next--
		s.Limits.Bytes = (s.Next-1)*4096 + 4096
		s.Limits.Reserve = 1
		b.Run(fmt.Sprintf("%d", s.Next-1), func(b *testing.B) {
			l, err := Restore(s, s.Account, s.Limits, func(Snapshot) error { b.Fatal("unexpected write"); return nil })
			must(b, err)
			b.ReportAllocs()
			for b.Loop() {
				if id, err := l.Reserve(last.Slot, 4096, false); id != 0 || err != ErrCapacity {
					b.Fatal(id, err)
				}
			}
			if !reflect.DeepEqual(l.Snapshot(), s) {
				b.Fatal("rejection changed confirmed state")
			}
		})
	}
}
