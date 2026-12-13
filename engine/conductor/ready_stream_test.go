package conductor

import (
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestReadyStreamsMixed(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	activeWriter(t, f, down, 0)
	var heads [MaxHeads]StreamHead
	heads[0].Lengths = []uint64{16, 16}
	heads[1].Lengths = []uint64{1024}
	heads[MaxHeads-1].Lengths = []uint64{32, 32, 32}
	offer := func(dir estimate.Direction, at time.Duration, slot, count int) Ticket {
		t.Helper()
		got, g, wait, err := f.BeginReadyStreams(1, dir, heads[:], at)
		if got != slot || g.Writes != count || err != nil || wait != 0 {
			t.Fatal(got, g, wait, err)
		}
		return g.Ticket
	}
	settle := func(k Ticket, at time.Duration) {
		t.Helper()
		if f.WriterDone(k, true, at) != nil || f.Finish(k, at, estimate.Measured) != nil {
			t.Fatal("settle")
		}
	}
	first := offer(up, 0, 0, 2)
	opposite := offer(down, 0, 0, 2)
	blocked := func(at time.Duration) time.Duration {
		t.Helper()
		i, g, wait, err := f.BeginReadyStreams(1, up, heads[:], at)
		if err != ErrBusy || i != -1 || g != (StreamGrant{}) {
			t.Fatal("bypass", i, g, err)
		}
		return wait
	}
	if blocked(ms) != 0 {
		t.Fatal("expected writer wakeup")
	}
	settle(first, ms)
	settle(opposite, ms)
	at := blocked(ms)
	if at <= ms {
		t.Fatal("expected pacing wakeup")
	}
	settle(offer(up, at, 1, 1), at+ms)
	settle(offer(up, at+20*ms, MaxHeads-1, 3), at+21*ms)
	// The cursor wraps at slot 64 and is shared with plain heads.
	i, k, _, err := f.BeginReady(1, up, []WriteHead{{0, 16}, {0, 32}}, at+40*ms)
	if err != nil || i != 0 {
		t.Fatal("plain head", i, err)
	}
	settle(k, at+41*ms)
	settle(offer(up, at+60*ms, 1, 1), at+61*ms)
	if x := f.lanes[up].sample; x.Verified != 5 || x.VerifiedBytes != 2192 {
		t.Fatal(x)
	}
}

func TestReadyStreamsAtomic(t *testing.T) {
	f := writerFlight(t, 1)
	activeWriter(t, f, up, 0)
	first := StreamHead{0, []uint64{16}}
	reject := func(epoch uint64, d estimate.Direction, at time.Duration, a []StreamHead, want error) {
		t.Helper()
		before, w := *f, *f.writers[up][0]
		i, g, r, err := f.BeginReadyStreams(epoch, d, a, at)
		if i != -1 || g != (StreamGrant{}) || r != 0 || err != want || *f != before || *f.writers[up][0] != w {
			t.Fatal("invalid offer admitted or mutated state", i, g, r, err)
		}
	}
	for _, bad := range []StreamHead{{-1, []uint64{1}}, {1, []uint64{1}}, {0, []uint64{1, 0}}, {0, []uint64{1, 1025}}, {0, make([]uint64, MaxStreamWrites+1)}} {
		reject(1, up, ms, []StreamHead{first, bad}, ErrInput)
	}
	reject(1, up, ms, nil, ErrInput)
	reject(1, up, ms, make([]StreamHead, MaxHeads+1), ErrInput)
	reject(2, up, ms, []StreamHead{first}, ErrEpoch)
	reject(1, 3, ms, []StreamHead{first}, ErrInput)
	reject(1, up, -ms, []StreamHead{first}, ErrInput)
	if i, g, r, err := f.BeginReadyStreams(1, up, []StreamHead{{Preferred: -1}}, ms); i != -1 || err != ErrBusy || g != (StreamGrant{}) || r != 0 || f.last != ms || f.lanes[up].blocked {
		t.Fatal("empty offer")
	}
}

func TestReadyStreamsReference(t *testing.T) {
	// Match a caller rotating sources by hand. Vary the prefix available
	// at each slot, include holes, and change the offered span.
	f := writerFlight(t, 2)
	for i := range 2 {
		activeWriter(t, f, up, i)
	}
	rng := rand.New(rand.NewPCG(42, 101))
	cursor := 0
	for j := range 2000 {
		var heads [MaxHeads]StreamHead
		var sizes [MaxHeads][MaxStreamWrites]uint64
		n := 1 + rng.IntN(MaxHeads)
		for i := range heads[:n] {
			if rng.IntN(3) != 0 {
				continue
			}
			a := sizes[i][:1+rng.IntN(MaxStreamWrites)]
			for k := range a {
				a[k] = 1 + uint64(rng.IntN(512))
			}
			heads[i] = StreamHead{rng.IntN(2), a}
		}
		start := cursor
		if start >= n {
			start = 0
		}
		want := -1
		for k := range n {
			i := (start + k) % n
			if len(heads[i].Lengths) > 0 {
				want = i
				break
			}
		}
		now := time.Duration(j) * 20 * ms
		got, g, retry, err := f.BeginReadyStreams(1, up, heads[:n], now)
		if got != want || retry != 0 {
			t.Fatal(j, got, want, retry)
		}
		if want == -1 {
			if err != ErrBusy || g != (StreamGrant{}) {
				t.Fatal("idle")
			}
			if int(f.lanes[up].nextHead) != cursor {
				t.Fatal("idle offer changed cursor")
			}
			continue
		}
		cursor = want + 1
		h := heads[want]
		var bytes uint64
		count := 0
		for _, x := range h.Lengths {
			if bytes+x > 1024 {
				break
			}
			bytes += x
			count++
		}
		if err != nil || g.Bytes != bytes || g.Writes != count || g.Ticket.Path() != h.Preferred {
			t.Fatal(j, g, h, err)
		}
		if f.Finish(g.Ticket, now+ms, estimate.Measured) != nil || f.WriterDone(g.Ticket, true, now+ms) != nil {
			t.Fatal("settlement")
		}
	}
}

func BenchmarkReadyOffers(b *testing.B) {
	for _, n := range []int{1, 8, MaxHeads} {
		for _, width := range []int{0, 1, MaxStreamWrites} {
			b.Run(strconv.Itoa(n)+"/"+strconv.Itoa(width), func(b *testing.B) {
				f, err := NewWriterFlight(1, 0, Config{Accounts: 1, Unit: 16384, Ceiling: 256 << 10, Target: 200 * ms})
				if err != nil {
					b.Fatal(err)
				}
				w, err := f.BindWriter(1, up, 0, 0)
				if err != nil || w.SetReady(true, 0) != nil {
					b.Fatal("setup")
				}
				var sizes [MaxStreamWrites]uint64
				for i := range sizes {
					sizes[i] = 1024
				}
				plain, group := make([]WriteHead, n), make([]StreamHead, n)
				for i := range plain {
					plain[i].Bytes = 1024
					group[i].Lengths = sizes[:width]
				}
				var now time.Duration
				b.ReportAllocs()
				for b.Loop() {
					var k Ticket
					if width == 0 {
						_, k, _, err = f.BeginReady(1, up, plain, now)
					} else {
						var g StreamGrant
						_, g, _, err = f.BeginReadyStreams(1, up, group, now)
						k = g.Ticket
						if g.Writes != width {
							b.Fatal(g)
						}
					}
					now += 10 * ms
					if err != nil || f.WriterDone(k, true, now) != nil || f.Finish(k, now, estimate.Measured) != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
