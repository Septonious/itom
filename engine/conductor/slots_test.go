package conductor

import (
	"math/rand/v2"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// The reference deliberately uses an independent linear search. Retire
// out of order, settle twice, fill all slots, and reuse at the same offset.
func TestPendingSlotOracle(t *testing.T) {
	const paths = 8
	f, err := NewFlight(1, 0, Config{Accounts: paths, Unit: 1024, Ceiling: paths * slots * 1024, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	var model [2][paths][slots]Ticket
	rng := rand.New(rand.NewPCG(8192, 11))
	for step := 1; step <= 50000; step++ {
		at := time.Duration(step) * time.Millisecond
		d, path := estimate.Direction(rng.IntN(2)), rng.IntN(paths)
		row := &model[d][path]
		i := rng.IntN(slots)
		if row[i].id != 0 && rng.IntN(2) == 0 {
			if err := f.Finish(row[i], at, estimate.Measured); err != nil {
				t.Fatal(step, err)
			}
			if err := f.Finish(row[i], at, estimate.Measured); err != ErrTicket {
				t.Fatal(step, "stale", err)
			}
			row[i] = Ticket{}
		} else {
			want := -1
			for j, ticket := range row {
				if ticket.id == 0 {
					want = j
					break
				}
			}
			result, err := f.Begin(1, d, path, 1024, at)
			if want < 0 {
				if err != ErrBusy {
					t.Fatal(step, "full", err)
				}
			} else {
				if err != nil || result.index != want {
					t.Fatal(step, result.index, want, err)
				}
				row[want] = result
			}
		}
		if f.lanes[d].hasWork(path) != (*row != [slots]Ticket{}) {
			t.Fatal(step, "work mismatch")
		}
	}
}

func BenchmarkSlotRecycle(b *testing.B) {
	f, err := NewFlight(1, 0, Config{Accounts: 8, Unit: 1024, Ceiling: 8 * slots * 1024, Target: 200 * ms})
	if err != nil {
		b.Fatal(err)
	}
	for range slots - 1 {
		if _, err := f.Begin(1, up, 0, 1024, 0); err != nil {
			b.Fatal(err)
		}
	}
	at := ms
	b.ReportAllocs()
	for b.Loop() {
		ticket, err := f.Begin(1, up, 0, 1024, at)
		if err != nil {
			b.Fatal(err)
		}
		at += ms
		if err = f.Finish(ticket, at, estimate.Measured); err != nil {
			b.Fatal(err)
		}
	}
}
