package conductor

import (
	"math"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestPacingBoundaries(t *testing.T) {
	f := controller(t)
	const interval = 3937500 * time.Nanosecond
	grant := func(d estimate.Direction, n uint64, at time.Duration) Ticket {
		t.Helper()
		ticket, retry, err := f.BeginPaced(1, d, 0, n, at)
		if err != nil || retry != 0 {
			t.Fatal(ticket, retry, err)
		}
		return ticket
	}
	wait := func(at, until time.Duration) {
		t.Helper()
		l := &f.lanes[up]
		used, sent, refill := l.used, l.sent, l.refill
		ticket, retry, err := f.BeginPaced(1, up, 1, 1, at)
		if ticket != (Ticket{}) || err != ErrBusy || retry != until || used != l.used || sent != l.sent || refill != l.refill {
			t.Fatal("incorrect hold", ticket, retry, err)
		}
	}
	a := grant(up, 512, 0)
	grant(up, 512, 0)
	wait(0, interval)
	grant(down, 1024, 0)
	finish(t, f, a, ms, estimate.Measured)
	wait(interval-1, interval)
	grant(up, 1024, interval+interval/8)
	wait(interval+interval/8, 2*interval)
	grant(up, 1024, time.Second)
	wait(time.Second, time.Second+interval)
	if _, err := f.Begin(1, up, 1, 1, time.Second); err != ErrInput {
		t.Fatal("bypass", err)
	}
	if _, _, err := f.BeginPaced(1, up, 0, 1, 0); err != ErrInput {
		t.Fatal("clock regression", err)
	}
	if _, _, err := f.BeginPaced(2, up, 0, 1, time.Hour); err != ErrEpoch {
		t.Fatal("stale epoch", err)
	}
	if _, _, err := f.BeginPaced(1, up, 0, 1, math.MaxInt64); err != ErrInput {
		t.Fatal("wrapped deadline", err)
	}
	grant(up, 1024, time.Second+interval)
	grant(up, 512, time.Second+2*interval)
	wait(time.Second+2*interval, 0) // Full flight needs progress, not a timer.
}

func TestPacingFullPathDoesNotConsumeBatch(t *testing.T) {
	f := controller(t)
	for range slots {
		if _, _, err := f.BeginPaced(1, up, 0, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, retry, err := f.BeginPaced(1, up, 0, 1024, ms*20); err != ErrBusy || retry != 0 {
		t.Fatal(retry, err)
	}
	if _, _, err := f.BeginPaced(1, up, 1, 1024, ms*20); err != nil {
		t.Fatal(err)
	}
	begin(t, f, down, ms*21)
	if _, _, err := f.BeginPaced(1, down, 0, 1, ms*21); err != ErrInput {
		t.Fatal(err)
	}
}

func TestPacingAllocations(t *testing.T) {
	f := controller(t)
	var now time.Duration
	allocs := testing.AllocsPerRun(1000, func() {
		now += 20 * ms
		ticket, _, err := f.BeginPaced(1, up, 0, 1024, now)
		if err != nil {
			t.Fatal(err)
		}
		if err = f.Finish(ticket, now+ms, estimate.Measured); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatal(allocs)
	}
}
