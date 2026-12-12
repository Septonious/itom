package estimate

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestAuditSequenceWindowEdges(t *testing.T) {
	var p timingPath
	for _, x := range []struct {
		seq  uint64
		want bool
	}{
		{0, false},
		{256, true},
		{1, true},
		{1, false},
		{257, true},
		{1, false},
		{2, true},
		{math.MaxUint64, true},
		{math.MaxUint64 - 255, true},
		{math.MaxUint64 - 256, false},
		{math.MaxUint64, false},
		{1, false},
	} {
		if got := p.remember(x.seq); got != x.want {
			t.Fatalf("seq=%d: got %v want %v", x.seq, got, x.want)
		}
	}
}

func FuzzAuditSequenceWindow(f *testing.F) {
	seed := make([]byte, 8*8)
	for i, seq := range []uint64{256, 1, 257, 1, 2, math.MaxUint64, math.MaxUint64 - 255, math.MaxUint64 - 256} {
		binary.LittleEndian.PutUint64(seed[8*i:], seq)
	}
	f.Add(seed)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			data = data[:4096]
		}
		var actual timingPath
		var highest uint64
		seen := map[uint64]bool{}
		for len(data) >= 8 {
			seq := binary.LittleEndian.Uint64(data)
			data = data[8:]
			tooOld := highest >= dedupWindow && seq <= highest-dedupWindow
			want := seq != 0 && !tooOld && !seen[seq]
			if want {
				if seq > highest {
					highest = seq
				}
				seen[seq] = true
				for old := range seen {
					if highest >= dedupWindow && old <= highest-dedupWindow {
						delete(seen, old)
					}
				}
			}
			if got := actual.remember(seq); got != want {
				t.Fatalf("seq=%d high=%d got=%v want=%v", seq, highest, got, want)
			}
			if actual.high != highest {
				t.Fatal("highest sequence mismatch")
			}
		}
	})
}

func TestAuditLateCallbacksAndSnapshotIsolation(t *testing.T) {
	e, err := NewEstimator(1, 1, time.Second, time.Millisecond, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	o := observation(1)
	o.At = time.Second
	if ok, err := e.Fold(o); err != nil || !ok {
		t.Fatal(ok, err)
	}
	first, err := e.Model(2 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// A delayed callback from the same clock is valid, but cannot make
	// an already expired observation fresh.
	o.Sequence = 2
	o.At = 500 * time.Millisecond
	if ok, err := e.Fold(o); err != nil || !ok {
		t.Fatal(ok, err)
	}
	second, err := e.Model(2 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	d := second.Timing.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded]
	if d.Count != 1 || d.Age != time.Second || d.State != Fresh {
		t.Fatal(d)
	}
	second.Timing.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded] = Distribution{}
	second.Capacity.Paths[0][Upload] = CapacityPath{QueueState: Fresh}
	third, err := e.Model(2 * time.Second)
	if err != nil || third.Timing.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded] != d ||
		first.Timing.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded] != d ||
		third.Capacity.Paths[0][Upload].QueueState != Unknown {
		t.Fatal("snapshot alias or unexpected mutation", err)
	}
	if err := e.Reset(2); err != nil {
		t.Fatal(err)
	}
	if ok, err := e.Fold(o); ok || err != nil {
		t.Fatal("old callback accepted", ok, err)
	}
	reset, err := e.Model(0)
	if err != nil || reset.Timing.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded].State != Unknown {
		t.Fatal("old state survived reset", err)
	}
}

func TestAuditCapacityRateOverflowIsAtomic(t *testing.T) {
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(0, 0, 0, false))
	bad := CounterSample{Generation: 1, At: 250 * time.Millisecond, Totals: Counters{DeliveredBytes: math.MaxUint64, WireBytes: math.MaxUint64}}
	if ok, err := c.Fold(bad); ok || err == nil {
		t.Fatal("overflow accepted", ok, err)
	}
	foldCapacity(t, c, sampleAt(250*time.Millisecond, 65536, 70000, true))
	got, err := c.Model(250 * time.Millisecond)
	if err != nil || got.Paths[0][Upload].Observed.UsefulBPS != 2097152 {
		t.Fatal("overflow changed baseline", err)
	}
}

func BenchmarkAuditTimingSnapshot(b *testing.B) {
	for _, paths := range []int{1, 8, maxPaths} {
		b.Run(fmt.Sprintf("paths_%d", paths), func(b *testing.B) {
			m, err := NewTiming(1, paths, time.Second)
			if err != nil {
				b.Fatal(err)
			}
			for p := 0; p < paths; p++ {
				for d := Direction(0); d < directions; d++ {
					for k := Kind(0); k < kinds; k++ {
						for i := 1; i <= 2*history; i++ {
							o := observation(uint64(i))
							o.Path, o.Direction, o.Kind, o.Phase = p, d, k, Phase(i%2)
							o.LiteralBytes = 4096
							if ok, err := m.Fold(o); !ok || err != nil {
								b.Fatal(ok, err)
							}
						}
					}
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := m.Model(time.Second); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
