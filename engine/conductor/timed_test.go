package conductor

import (
	"itom.local/engine/estimate"
	"testing"
	"time"
)

func TestTimedStreamsBoundedTurns(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	activeWriter(t, f, down, 0)
	heads := []StreamHead{{0, []uint64{64}}, {0, []uint64{128, 128}}, {0, []uint64{512}}}
	since := []time.Duration{100 * ms, 0, 50 * ms}
	grant := func(d estimate.Direction, now time.Duration, want int) Ticket {
		t.Helper()
		i, g, r, err := f.BeginTimedStreams(1, d, heads, since, now)
		if i != want || err != nil || r != 0 || g.Writes != len(heads[i].Lengths) {
			t.Fatal(now, i, want, err)
		}
		return g.Ticket
	}
	settle := func(k Ticket, at time.Duration) {
		t.Helper()
		if f.WriterDone(k, true, at) != nil || f.Finish(k, at, estimate.Measured) != nil {
			t.Fatal("settle")
		}
	}
	a := grant(up, 100*ms, 1)
	if i, g, r, err := f.BeginTimedStreams(1, up, heads, since, 101*ms); i != -1 || err != ErrBusy || r != 0 || g != (StreamGrant{}) {
		t.Fatal("busy turn")
	}
	settle(a, 102*ms)
	settle(grant(up, 110*ms, 1), 111*ms)
	settle(grant(up, 120*ms, 0), 121*ms)
	// The same offers on the other direction have a fresh allowance.
	settle(grant(down, 121*ms, 1), 122*ms)
	settle(grant(up, 130*ms, 1), 131*ms)
	// Empty slots are ignored and equal ages respect the rotating turn.
	heads[0].Lengths = nil
	since[0], since[1], since[2] = -ms, 135*ms, 135*ms
	settle(grant(up, 140*ms, 2), 141*ms)
}

func TestTimedStreamsWaitBoundary(t *testing.T) {
	for _, age := range []time.Duration{30*ms - 1, 30 * ms, 30*ms + 1} {
		f := writerFlight(t, 1)
		activeWriter(t, f, up, 0)
		heads := []StreamHead{{0, []uint64{1}}, {0, []uint64{1024}}}
		i, g, r, err := f.BeginTimedStreams(1, up, heads, []time.Duration{100*ms - age, 0}, 100*ms)
		want := 0
		if age < 30*ms {
			want = 1
		}
		if i != want || g.Writes != 1 || err != nil || r != 0 {
			t.Fatal(age, i, g, err)
		}
	}
}

func TestTimedStreamsInput(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	heads := []StreamHead{{0, []uint64{1}}, {0, []uint64{1}}}
	before, w := *f, *f.writers[up][0]
	for _, times := range [][]time.Duration{nil, {ms}, {0, 0, 0}, {0, -1}, {0, ms + 1}} {
		i, g, r, err := f.BeginTimedStreams(1, up, heads, times, ms)
		if i != -1 || g != (StreamGrant{}) || r != 0 || err != ErrInput || *f != before || *f.writers[up][0] != w {
			t.Fatal("invalid schedule", times, err)
		}
	}
	if _, _, _, err := f.BeginTimedStreams(2, up, heads, nil, ms); err != ErrEpoch {
		t.Fatal("stale epoch", err)
	}
}

func TestTimedStreamsPersistentBacklog(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	var heads [MaxHeads]StreamHead
	var times [MaxHeads]time.Duration
	var n [MaxHeads]int
	for i := range heads {
		heads[i].Lengths = []uint64{1}
	}
	// A hot source always offers the oldest write. Even sources with
	// a constantly fresh eligible write must take their rotating turn.
	for j := range 3 * MaxHeads {
		now := time.Duration(1+j) * 10 * ms
		for i := 1; i < len(times); i++ {
			times[i] = now
		}
		i, g, _, err := f.BeginTimedStreams(1, up, heads[:], times[:], now)
		if err != nil || f.WriterDone(g.Ticket, true, now+ms) != nil || f.Finish(g.Ticket, now+ms, estimate.Measured) != nil {
			t.Fatal(err)
		}
		n[i]++
	}
	for i, c := range n {
		if c == 0 {
			t.Fatal("starved", i)
		}
	}
}

func BenchmarkTimedStreams(b *testing.B) {
	f, err := NewWriterFlight(1, 0, Config{Accounts: 4, Unit: 64 << 10, Ceiling: 2 << 20, Target: 200 * ms})
	if err != nil {
		b.Fatal(err)
	}
	w, err := f.BindWriter(1, up, 0, 0)
	if err != nil || w.SetReady(true, 0) != nil {
		b.Fatal("writer")
	}
	heads := [5]StreamHead{}
	for i := range 4 {
		heads[i].Lengths = []uint64{64 << 10}
	}
	heads[4].Lengths = []uint64{1024, 1024, 1024, 1024, 1024, 1024, 1024, 1024}
	var since [5]time.Duration
	now := 100 * ms
	b.ReportAllocs()
	for b.Loop() {
		for j := range since {
			since[j] = now - time.Duration(j)*ms
		}
		i, g, _, err := f.BeginTimedStreams(1, up, heads[:], since[:], now)
		now += 10 * ms
		if err != nil || g.Writes != len(heads[i].Lengths) || f.WriterDone(g.Ticket, true, now) != nil || f.Finish(g.Ticket, now, estimate.Measured) != nil {
			b.Fatal(err)
		}
	}
}
