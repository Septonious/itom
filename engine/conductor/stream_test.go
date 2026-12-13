package conductor

import (
	"math/rand/v2"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestStreamWholePrefix(t *testing.T) {
	f := writerFlight(t, 2)
	activeWriter(t, f, up, 1)
	sizes := []uint64{240, 512, 300, 64}
	g, retry, err := f.BeginStream(1, up, 0, sizes, 0)
	if err != nil || retry != 0 || g.Writes != 2 || g.Bytes != 752 || g.Ticket.Path() != 1 || f.lanes[up].used != 752 {
		t.Fatal(g, retry, err)
	}
	sizes[0] = 1
	if err = f.WriterDone(g.Ticket, true, ms); err != nil {
		t.Fatal(err)
	}
	// The third write cannot be split to fit the 272 remaining bytes.
	z, at, err := f.BeginStream(1, up, 0, sizes[2:], ms)
	if err != ErrBusy || at <= ms || z != (StreamGrant{}) {
		t.Fatal(z, at, err)
	}
	next, _, err := f.BeginStream(1, up, 0, sizes[2:], at)
	if err != nil || next.Writes != 2 || next.Bytes != 364 {
		t.Fatal(next, err)
	}
	if f.Finish(g.Ticket, 100*ms, estimate.Measured) != nil || f.Finish(g.Ticket, 100*ms, estimate.Measured) != ErrTicket ||
		f.Finish(next.Ticket, 150*ms, estimate.Ambiguous) != nil {
		t.Fatal("settlement")
	}
	if _, _, err = f.BeginStream(1, up, 0, []uint64{12}, 200*ms); err != ErrBusy {
		t.Fatal("unjoined writer", err)
	}
	v := tick(t, f, MinTick).Directions[up]
	if v.Verified != 1 || v.VerifiedBytes != 752 || v.Ambiguous != 1 || v.InFlight != 0 {
		t.Fatal(v)
	}
}

func TestStreamRejectsInvalid(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	before := *f
	for _, row := range []struct {
		epoch uint64
		dir   estimate.Direction
		slot  int
		sizes []uint64
		at    time.Duration
		err   error
	}{
		{2, up, 0, []uint64{1}, 0, ErrEpoch},
		{1, 2, 0, []uint64{1}, 0, ErrInput},
		{1, up, 1, []uint64{1}, 0, ErrInput},
		{1, up, 0, nil, 0, ErrInput},
		{1, up, 0, []uint64{1}, -1, ErrInput},
		{1, up, 0, []uint64{1024, 0}, 0, ErrInput},
		{1, up, 0, []uint64{4, ^uint64(0)}, 0, ErrInput},
		{1, up, 0, make([]uint64, MaxStreamWrites+1), 0, ErrInput},
	} {
		if g, r, err := f.BeginStream(row.epoch, row.dir, row.slot, row.sizes, row.at); err != row.err || g != (StreamGrant{}) || r != 0 || before != *f {
			t.Fatal(row, g, r, err)
		}
	}
}

func TestStreamPrefixReference(t *testing.T) {
	r := rand.New(rand.NewPCG(31, 46))
	for range 2000 {
		f := writerFlight(t, 4)
		d := estimate.Direction(r.IntN(2))
		activeWriter(t, f, d, 1)
		l := &f.lanes[d]
		l.limit = uint64(1 + r.IntN(65536))
		l.used = uint64(r.IntN(65537))
		l.sent = uint64(r.IntN(2049))
		l.refill = ms
		at := time.Duration(r.IntN(3)) * ms
		sizes := make([]uint64, 1+r.IntN(MaxStreamWrites))
		var total, want uint64
		count := 0
		for j := range sizes {
			sizes[j] = uint64(1 + r.IntN(1024))
			total += sizes[j]
			if total > 1024 || l.used+total > l.limit || (at < ms && l.sent+total > max(uint64(1024), l.limit/32)) {
				continue
			}
			count, want = j+1, total
		}
		g, _, err := f.BeginStream(1, d, 0, sizes, at)
		if count == 0 && err != ErrBusy || count != 0 && err != nil || g.Writes != count || g.Bytes != want {
			t.Fatal(sizes, g, count, want, err)
		}
	}
}

func BenchmarkStreamGrant(b *testing.B) {
	f, err := NewWriterFlight(1, 0, Config{Accounts: 1, Unit: 16384, Ceiling: 256 << 10, Target: 200 * ms})
	if err != nil {
		b.Fatal(err)
	}
	w, err := f.BindWriter(1, up, 0, 0)
	if err != nil || w.SetReady(true, 0) != nil {
		b.Fatal("writer")
	}
	var sizes [MaxStreamWrites]uint64
	for i := range sizes {
		sizes[i] = 1024
	}
	b.ReportAllocs()
	now := time.Duration(0)
	for b.Loop() {
		g, _, err := f.BeginStream(1, up, 0, sizes[:], now)
		now += 10 * ms
		if err != nil || g.Writes != len(sizes) || f.WriterDone(g.Ticket, true, now) != nil || f.Finish(g.Ticket, now, estimate.Measured) != nil {
			b.Fatal(err)
		}
	}
}
