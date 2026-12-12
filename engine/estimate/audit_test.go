package estimate

import (
	"math"
	"math/big"
	"testing"
	"time"
)

func TestAuditLiteralBoundaries(t *testing.T) {
	for _, x := range []struct {
		lo, hi uint64
		class SizeClass
	}{
		{0, 0, SizeUnknown},
		{1, 4096, SizeLE4K},
		{4097, 8192, SizeLE8K},
		{8193, 24576, SizeLE24K},
		{24577, 49152, SizeLE48K},
		{49153, 98304, SizeLE96K},
		{98305, MaxLiteralBytes, SizeGT96K},
	} {
		for _, n := range []uint64{x.lo, x.hi} {
			if got := ClassifyLiteral(n); got != x.class {
				t.Fatalf("length %d: got %d want %d", n, got, x.class)
			}
			if !validLiteralTotals(1, n, x.class) {
				t.Fatalf("valid boundary rejected: %d", n)
			}
		}
		if x.lo > 0 && validLiteralTotals(1, x.lo-1, x.class) {
			t.Fatalf("below lower bound: %+v", x)
		}
		if validLiteralTotals(1, x.hi+1, x.class) {
			t.Fatalf("above upper bound: %+v", x)
		}
	}
	for i := int(sizeClasses); i <= math.MaxUint8; i++ {
		if validLiteralTotals(0, 0, SizeClass(i)) || validLiteralTotals(1, 0, SizeClass(i)) {
			t.Fatalf("invalid class %d accepted", i)
		}
	}
	if validLiteralTotals(math.MaxUint64, math.MaxUint64, SizeLE8K) {
		t.Fatal("overflowing lower bound accepted")
	}
}

func TestAuditTimingScopeIsolationAndTTL(t *testing.T) {
	m := newTestTiming(t)
	for path := 0; path < 2; path++ {
		for d := Direction(0); d < directions; d++ {
			for k := Kind(0); k < kinds; k++ {
				for ph := Phase(0); ph < phases; ph++ {
					o := observation(uint64(ph)+1)
					o.Path, o.Direction, o.Kind, o.Phase = path, d, k, ph
					o.LiteralBytes = 4096
					record(t, m, o)
				}
			}
		}
	}
	for _, at := range []time.Duration{1500*time.Millisecond, 1500*time.Millisecond+1} {
		snap, err := m.Model(at)
		if err != nil { t.Fatal(err) }
		for _, p := range snap.Paths {
			for d := Direction(0); d < directions; d++ {
				for k := Kind(0); k < kinds; k++ {
					for ph := Phase(0); ph < phases; ph++ {
						got := p.Measurements[d][k][ph]
						if got != p.BySize[d][k][SizeLE4K][ph] {
							t.Fatal("cohort disagrees with aggregate")
						}
						if got.Age != at-500*time.Millisecond { t.Fatal(got) }
						if at == 1500*time.Millisecond {
							if got.State != Fresh || got.Count != 1 { t.Fatal(got) }
						} else if got.State != Stale || got.Count != 0 || got.Median != 0 {
							t.Fatal(got)
						}
						if p.BySize[d][k][SizeLE8K][ph].State != Unknown {
							t.Fatal("unobserved cohort populated")
						}
					}
				}
			}
		}
	}
}

func TestAuditCapacityRejectedSampleIsAtomic(t *testing.T) {
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(0, 0, 0, false))
	foldCapacity(t, c, sampleAt(time.Second, 65536, 70000, true))
	before, err := c.Model(time.Second)
	if err != nil { t.Fatal(err) }
	bad := sampleAt(2*time.Second, 131072, 140000, true)
	bad.Totals.CompletedLiteralBytes[SizeLE24K] = math.MaxUint64
	if ok, err := c.Fold(bad); ok || err == nil { t.Fatal("bad sample accepted") }
	after, err := c.Model(time.Second)
	if err != nil || after.Paths[0] != before.Paths[0] {
		t.Fatal("rejected sample changed snapshot", err)
	}
	foldCapacity(t, c, sampleAt(2*time.Second, 131072, 140000, true))
	after, err = c.Model(2*time.Second)
	if err != nil || after.Paths[0][Upload].Observed.UsefulBytes != 65536 {
		t.Fatal("rejected sample changed counter baseline", err)
	}
}

func FuzzAuditRateArithmetic(f *testing.F) {
	f.Add(uint64(0), int64(1))
	f.Add(uint64(math.MaxUint64), int64(math.MaxInt64))
	f.Add(uint64(math.MaxUint64), int64(1))
	f.Add(uint64(123456), int64(time.Second))
	f.Fuzz(func(t *testing.T, n uint64, ns int64) {
		got, ok := bps(n, time.Duration(ns))
		if ns <= 0 {
			if ok { t.Fatal("nonpositive interval") }
			return
		}
		want := new(big.Int).SetUint64(n)
		want.Mul(want, big.NewInt(8*int64(time.Second)))
		want.Quo(want, big.NewInt(ns))
		if ok != want.IsUint64() || (ok && got != want.Uint64()) {
			t.Fatalf("rate mismatch n=%d ns=%d got=%d ok=%v want=%s", n, ns, got, ok, want)
		}
	})
}

func FuzzAuditLiteralTotals(f *testing.F) {
	f.Add(uint64(0), uint64(0), uint8(255))
	f.Add(uint64(math.MaxUint64), uint64(math.MaxUint64), uint8(SizeLE4K))
	f.Add(uint64(3), uint64(12288), uint8(SizeLE4K))
	f.Fuzz(func(t *testing.T, count, sum uint64, raw uint8) {
		c := SizeClass(raw)
		got := validLiteralTotals(count, sum, c)
		var want bool
		if c == SizeUnknown {
			want = sum == 0
		} else if c < sizeClasses {
			lo := [...]uint64{0,1,4097,8193,24577,49153,98305}
			hi := [...]uint64{0,4096,8192,24576,49152,98304,MaxLiteralBytes}
			n := new(big.Int).SetUint64(count)
			lower := new(big.Int).Mul(n, new(big.Int).SetUint64(lo[c]))
			upper := new(big.Int).Mul(n, new(big.Int).SetUint64(hi[c]))
			v := new(big.Int).SetUint64(sum)
			want = v.Cmp(lower) >= 0 && v.Cmp(upper) <= 0
		}
		if got != want { t.Fatalf("count=%d sum=%d class=%d got=%v want=%v", count,sum,c,got,want) }
	})
}
