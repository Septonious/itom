package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestReadyBusyRetainsTurn(t *testing.T) {
	f := writerFlight(t, 1)
	w := activeWriter(t, f, up, 0)
	heads := []WriteHead{{0, 1}, {0, 1024}, {0, 1}}
	i, a, _, err := f.BeginReady(1, up, heads, 0)
	if i != 0 || err != nil {
		t.Fatal(i, err)
	}
	busy := func(at time.Duration) time.Duration {
		t.Helper()
		i, k, retry, err := f.BeginReady(1, up, heads, at)
		if i != -1 || k != (Ticket{}) || err != ErrBusy {
			t.Fatal("unexpected admission", i, err)
		}
		return retry
	}
	if busy(ms) != 0 {
		t.Fatal("physical owner still occupied")
	}
	finish(t, f, a, ms, estimate.Measured)
	if busy(ms) != 0 {
		t.Fatal("delivery did not end command")
	}
	if err = f.WriterDone(a, true, ms); err != nil {
		t.Fatal(err)
	}
	retry := busy(ms)
	if retry <= ms || f.lanes[up].used != 0 {
		t.Fatal("smaller head jumped stalled grant", retry)
	}
	if err = w.SetReady(false, retry); err != nil {
		t.Fatal(err)
	}
	if busy(retry) != 0 {
		t.Fatal("paused writer")
	}
	if err = w.SetReady(true, retry); err != nil {
		t.Fatal(err)
	}
	i, k, _, err := f.BeginReady(1, up, heads, retry)
	if err != nil || i != 1 || f.lanes[up].used != 1024 {
		t.Fatal("lost turn", i, err)
	}
	if err = f.WriterDone(k, true, retry+ms); err != nil {
		t.Fatal(err)
	}
	finish(t, f, k, retry+ms, estimate.Measured)
	i, k, _, err = f.BeginReady(1, up, heads, retry+10*ms)
	if err != nil || i != 2 {
		t.Fatal(i, err)
	}
	if err = f.WriterDone(k, true, retry+11*ms); err != nil {
		t.Fatal(err)
	}
	finish(t, f, k, retry+11*ms, estimate.Measured)
}

func TestReadySparseAndIndependent(t *testing.T) {
	f := writerFlight(t, 2)
	activeWriter(t, f, up, 0)
	activeWriter(t, f, up, 1)
	activeWriter(t, f, down, 0)
	heads := make([]WriteHead, MaxHeads)
	for _, i := range []int{1, 8, MaxHeads - 1} {
		heads[i] = WriteHead{0, 30}
	}
	for j, c := range []struct {
		d estimate.Direction
		i int
	}{{up, 1}, {up, 8}, {down, 1}, {up, MaxHeads - 1}, {down, 8}, {up, 1}, {down, MaxHeads - 1}} {
		at := time.Duration(j) * 10 * ms
		i, k, _, err := f.BeginReady(1, c.d, heads, at)
		if i != c.i || err != nil {
			t.Fatal(j, i, err)
		}
		if f.WriterDone(k, true, at+ms) != nil {
			t.Fatal("completion")
		}
		finish(t, f, k, at+ms, estimate.Measured)
	}
	clear(heads)
	if i, _, retry, err := f.BeginReady(1, up, heads, 70*ms); i != -1 || retry != 0 || err != ErrBusy {
		t.Fatal("empty heads", err)
	}
	heads[3] = WriteHead{1, 10}
	i, k, _, err := f.BeginReady(1, up, heads, 71*ms)
	if i != 3 || k.Path() != 1 || err != nil {
		t.Fatal("lone eligible head", i, err)
	}
	if f.WriterDone(k, true, 72*ms) != nil {
		t.Fatal("completion")
	}
	finish(t, f, k, 72*ms, estimate.Measured)
}

func TestReadyInvalidOffersAreAtomic(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	valid := WriteHead{0, 1}
	for _, a := range [][]WriteHead{nil, make([]WriteHead, MaxHeads+1), {valid, {0, 1025}}, {valid, {-1, 1}}, {valid, {1, 1}}} {
		if i, k, r, err := f.BeginReady(1, up, a, ms); i != -1 || k != (Ticket{}) || r != 0 || err != ErrInput {
			t.Fatal("invalid offer", i, err)
		}
	}
	if _, _, _, err := f.BeginReady(2, up, []WriteHead{valid}, ms); err != ErrEpoch {
		t.Fatal("stale epoch", err)
	}
	if _, _, _, err := f.BeginReady(1, 3, []WriteHead{valid}, ms); err != ErrInput {
		t.Fatal("invalid direction", err)
	}
	if _, _, _, err := f.BeginReady(1, up, []WriteHead{valid}, -ms); err != ErrInput {
		t.Fatal("invalid time", err)
	}
	if f.last != 0 || f.seq != 0 || f.lanes[up].used != 0 || f.lanes[up].nextHead != 0 {
		t.Fatal("mutation on bad input")
	}
}

func TestReadyNoAllocation(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	var heads [MaxHeads]WriteHead
	heads[MaxHeads-1] = WriteHead{0, 100}
	var at time.Duration
	if got := testing.AllocsPerRun(1000, func() {
		at += 10 * ms
		i, k, _, err := f.BeginReady(1, up, heads[:], at)
		if i != MaxHeads-1 || err != nil || f.WriterDone(k, true, at+ms) != nil || f.Finish(k, at+ms, estimate.Measured) != nil {
			panic("admission")
		}
	}); got != 0 {
		t.Fatal("allocations", got)
	}
}

func TestReadyWindowRecovery(t *testing.T) {
	f, err := NewWriterFlight(1, 0, Config{Accounts: 1, Unit: 1024, Ceiling: 1024, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	activeWriter(t, f, up, 0)
	heads := []WriteHead{{0, 1}, {0, 1024}}
	i, single, _, err := f.BeginReady(1, up, heads, 0)
	if i != 0 || err != nil || f.WriterDone(single, true, ms) != nil {
		t.Fatal(i, err)
	}
	for now := 10 * ms; now < 100*ms; now += 10 * ms {
		// A one-byte write fits the remaining 1023 bytes. Admitting it
		// repeatedly could prevent the waiting full unit from ever fitting.
		if i, k, r, err := f.BeginReady(1, up, heads, now); i != -1 || k != (Ticket{}) || r != 0 || err != ErrBusy || f.lanes[up].used != 1 {
			t.Fatal("credit blocked source lost priority", i, k, r, err)
		}
	}
	finish(t, f, single, 100*ms, estimate.Measured)
	i, k, _, err := f.BeginReady(1, up, heads, 100*ms)
	if i != 1 || err != nil || f.WriterDone(k, true, 110*ms) != nil {
		t.Fatal("did not resume bulk", i, err)
	}
	finish(t, f, k, 120*ms, estimate.Measured)
	heads[1] = WriteHead{}
	i, k, _, err = f.BeginReady(1, up, heads, 120*ms)
	if i != 0 || err != nil || f.WriterDone(k, true, 130*ms) != nil {
		t.Fatal("remaining small source", i, err)
	}
	finish(t, f, k, 140*ms, estimate.Measured)
}
