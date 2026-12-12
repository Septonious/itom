package estimate

import (
	"math"
	"testing"
	"time"
)

func capacityTest(t *testing.T) *Capacity {
	t.Helper()
	c, e := NewCapacity(1, 2, 3*time.Second, 250*time.Millisecond, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func sampleAt(at time.Duration, n, w uint64, busy bool) CounterSample {
	return CounterSample{Generation: 1, Path: 0, Direction: Upload, At: at, Totals: Counters{DeliveredBytes: n, WireBytes: w, Completed: SizeMix{SizeLE24K: n / (16 << 10)}, CompletedLiteralBytes: SizeMix{SizeLE24K: (n / (16 << 10)) * 16546}}, Busy: busy, Pending: 100, InFlight: 200, Window: 400}
}
func foldCapacity(t *testing.T, c *Capacity, s CounterSample) {
	t.Helper()
	if ok, e := c.Fold(s); !ok || e != nil {
		t.Fatal(ok, e)
	}
}
func TestCapacityUsesElapsedVerifiedBytes(t *testing.T) {
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(0, 0, 0, false))
	foldCapacity(t, c, sampleAt(time.Second, 12_500_000, 15_000_000, true))
	m, e := c.Model(time.Second)
	if e != nil {
		t.Fatal(e)
	}
	p := m.Paths[0][Upload]
	if p.Observed.UsefulBPS != 100_000_000 || p.Observed.WireBPS != 120_000_000 || p.Saturated != p.Observed || p.Pending != 100 || p.InFlight != 200 || p.Window != 400 {
		t.Fatalf("bad capacity: %+v", p)
	}
	if m.Paths[0][Download].Observed.State != Unknown || m.Paths[1][Upload].Observed.State != Unknown {
		t.Fatal("fabricated capacity")
	}
}
func TestCapacityDoesNotUseAppendAsUsefulDelivery(t *testing.T) {
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(0, 0, 0, false))
	foldCapacity(t, c, sampleAt(time.Second, 0, 1_000_000, true))
	m, _ := c.Model(time.Second)
	p := m.Paths[0][Upload]
	if p.Observed.UsefulBPS != 0 || p.Observed.WireBPS != 8_000_000 || p.Saturated.UsefulBytes != 0 {
		t.Fatal(p)
	}
}
func TestCapacityApplicationLimitedDoesNotRefreshBusyEstimate(t *testing.T) {
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(0, 0, 0, false))
	foldCapacity(t, c, sampleAt(time.Second, 10_000_000, 12_000_000, true))
	for i := 2; i <= 5; i++ {
		foldCapacity(t, c, sampleAt(time.Duration(i)*time.Second, 10_000_000+uint64(i-1)*1000, 12_000_000+uint64(i-1)*2000, false))
	}
	m, _ := c.Model(5 * time.Second)
	p := m.Paths[0][Upload]
	if p.Observed.UsefulBPS != 8000 || p.Saturated.UsefulBPS != 80_000_000 || p.Saturated.State != Stale || p.QueueState != Fresh {
		t.Fatalf("bad aging %+v", p)
	}
}
func TestCapacityBaselineGapAndEpoch(t *testing.T) {
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(time.Second, 1000, 2000, false))
	m, _ := c.Model(time.Second)
	if m.Paths[0][Upload].Observed.State != Unknown {
		t.Fatal("first sample is not a delta")
	}
	foldCapacity(t, c, sampleAt(2*time.Second, 2000, 4000, true))
	foldCapacity(t, c, sampleAt(4*time.Second, 3000, 6000, true))
	m, _ = c.Model(4 * time.Second)
	if m.Paths[0][Upload].Saturated.State != Unknown {
		t.Fatal("gap incorrectly inferred")
	}
	if e := c.Reset(2); e != nil {
		t.Fatal(e)
	}
	if ok, e := c.Fold(sampleAt(5*time.Second, 5000, 6000, true)); ok || e != nil {
		t.Fatal(ok, e)
	}
	s := sampleAt(0, 0, 0, false)
	s.Generation = 2
	foldCapacity(t, c, s)
	m, _ = c.Model(0)
	if m.Generation != 2 || m.Paths[0][Upload].Observed.State != Unknown {
		t.Fatal(m)
	}
}
func TestCapacityRejectsCounterRegressionAndInvalidCadence(t *testing.T) {
	c := capacityTest(t)
	s := sampleAt(time.Second, 100000, 120000, true)
	foldCapacity(t, c, s)
	if ok, e := c.Fold(s); ok || e != nil {
		t.Fatal(ok, e)
	}
	for _, bad := range []CounterSample{sampleAt(900*time.Millisecond, 200000, 240000, true), sampleAt(1100*time.Millisecond, 200000, 240000, true), sampleAt(2*time.Second, 90000, 240000, true), sampleAt(2*time.Second, 200000, 100000, true), func() CounterSample {
		x := sampleAt(2*time.Second, 200000, 240000, true)
		x.Totals.Completed = SizeMix{}
		return x
	}(), func() CounterSample { x := sampleAt(2*time.Second, 200000, 240000, true); x.Generation = 2; return x }()} {
		if ok, e := c.Fold(bad); ok || e == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	foldCapacity(t, c, sampleAt(2*time.Second, 200000, 240000, true))
	if _, e := c.Model(time.Second); e == nil {
		t.Fatal("rewind")
	}
}
func TestCapacityNoOverflowAndNoFoldAllocation(t *testing.T) {
	if _, ok := bps(math.MaxUint64, time.Nanosecond); ok {
		t.Fatal("overflow accepted")
	}
	if v, ok := bps(1000, time.Second); !ok || v != 8000 {
		t.Fatal(v, ok)
	}
	c := capacityTest(t)
	foldCapacity(t, c, sampleAt(0, 0, 0, false))
	var i uint64
	if n := testing.AllocsPerRun(1000, func() {
		i++
		s := sampleAt(time.Duration(i)*time.Second, i*65536, i*70000, true)
		if ok, e := c.Fold(s); !ok || e != nil {
			panic("fold")
		}
	}); n != 0 {
		t.Fatal(n)
	}
}
func TestLiteralSizeCohorts(t *testing.T) {
	m := newTestTiming(t)
	for i, n := range []uint64{0, 4095, 4096, 4097, 16400, 32800, 65698, 100000} {
		o := observation(uint64(i + 1))
		o.LiteralBytes = n
		o.Duration = time.Duration(i+1) * time.Millisecond
		record(t, m, o)
	}
	s, _ := m.Model(time.Second)
	d := s.Paths[0].BySize[Upload][VerifiedDelivery]
	for _, x := range []struct {
		k SizeClass
		n int
	}{{SizeUnknown, 1}, {SizeLE4K, 2}, {SizeLE8K, 1}, {SizeLE24K, 1}, {SizeLE48K, 1}, {SizeLE96K, 1}, {SizeGT96K, 1}} {
		if d[x.k][Loaded].Count != x.n {
			t.Fatal(x, d[x.k][Loaded])
		}
	}
	if s.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded].Count != 8 {
		t.Fatal("aggregate lost")
	}
	o := observation(9)
	o.LiteralBytes = MaxLiteralBytes + 1
	if ok, e := m.Fold(o); ok || e == nil {
		t.Fatal("oversize accepted")
	}
}

func TestCapacityRejectsImpossibleLiteralDeltas(t *testing.T) {
	c := capacityTest(t)
	s := CounterSample{Generation: 1, Totals: Counters{Completed: SizeMix{SizeLE4K: 2}, CompletedLiteralBytes: SizeMix{SizeLE4K: 6000}}}
	foldCapacity(t, c, s)
	s.At = time.Second
	s.Totals.Completed[SizeLE4K]++
	s.Totals.CompletedLiteralBytes[SizeLE4K] += 4097 // cumulative mean is plausible, delta isn't
	if ok, e := c.Fold(s); ok || e == nil {
		t.Fatal("impossible size delta accepted")
	}
	s.Totals.CompletedLiteralBytes[SizeLE4K]--
	foldCapacity(t, c, s)
	s.At = 2 * time.Second
	s.Totals.Completed[SizeUnknown] = 1
	s.Totals.CompletedLiteralBytes[SizeUnknown] = 1
	if ok, e := c.Fold(s); ok || e == nil {
		t.Fatal("unknown literal length fabricated")
	}
}
