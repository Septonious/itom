package conductor

import (
	"itom.local/engine/estimate"
	"testing"
	"time"
)

func compare(t *testing.T, first, second estimate.SizeMix, busy bool, delivered uint64) Comparison {
	t.Helper()
	c, e := estimate.NewCapacity(1, 1, 3*time.Second, 250*time.Millisecond, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s := estimate.CounterSample{Generation: 1}
	fold := func() {
		if ok, e := c.Fold(s); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	fold()
	s.At = time.Second
	s.Busy = true
	s.Totals.DeliveredBytes = 65536
	s.Totals.WireBytes = 66000
	s.Totals.Completed = first
	for i, n := range first {
		s.Totals.CompletedLiteralBytes[i] = n * representative(estimate.SizeClass(i))
	}
	fold()
	a, _ := c.Model(s.At)
	s.At = 2 * time.Second
	s.Busy = busy
	s.Totals.DeliveredBytes += delivered
	s.Totals.WireBytes += 66000
	for i, v := range second {
		s.Totals.Completed[i] += v
		s.Totals.CompletedLiteralBytes[i] += v * representative(estimate.SizeClass(i))
	}
	fold()
	b, _ := c.Model(s.At)
	return CompareCapacity(a, b, 0, estimate.Upload, 2*time.Second, 1, .1, .1)
}
func TestSizeMixChangeIsNotCongestion(t *testing.T) {
	small := estimate.SizeMix{estimate.SizeLE24K: 4}
	large := estimate.SizeMix{estimate.SizeLE96K: 1}
	v := compare(t, small, large, true, 32768)
	if v.Verdict != WorkloadChanged || v.MixDistance != 1 || v.CurrentBPS != 0 {
		t.Fatal(v)
	}
}
func TestComparableGoodputAndApplicationLimited(t *testing.T) {
	mix := estimate.SizeMix{estimate.SizeLE24K: 4}
	v := compare(t, mix, mix, true, 32768)
	if v.Verdict != Comparable || v.PreviousBPS != 524288 || v.CurrentBPS != 262144 {
		t.Fatal(v)
	}
	if v = compare(t, mix, mix, false, 32768); v.Verdict != Insufficient {
		t.Fatal(v)
	}
}
func TestUnknownMixAndNoProgress(t *testing.T) {
	mix := estimate.SizeMix{estimate.SizeUnknown: 4}
	if v := compare(t, mix, mix, true, 32768); v.Verdict != Insufficient {
		t.Fatal(v)
	}
	if v := compare(t, mix, estimate.SizeMix{}, true, 0); v.Verdict != NoProgress {
		t.Fatal(v)
	}
}
func TestDeliveryDelayUsesSameSizeAndKind(t *testing.T) {
	m, e := estimate.NewTiming(1, 1, 3*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	var seq uint64
	add := func(k estimate.Kind, p estimate.Phase, n uint64, d time.Duration) {
		seq++
		o := estimate.Observation{Generation: 1, Sequence: seq, Direction: estimate.Upload, Kind: k, Phase: p, At: time.Second, Duration: d, LiteralBytes: n}
		if ok, e := m.Fold(o); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	for i := 0; i < 8; i++ {
		add(estimate.VerifiedDelivery, estimate.Idle, 16400, 30*time.Millisecond)
		add(estimate.VerifiedDelivery, estimate.Loaded, 65698, 200*time.Millisecond)
		add(estimate.AppendCompletion, estimate.Loaded, 16400, 120*time.Millisecond)
	}
	snap, _ := m.Model(time.Second)
	if v := CompareDeliveryDelay(snap.Paths[0], estimate.Upload, estimate.SizeLE24K, 8, time.Second, .1); v.Known {
		t.Fatal("different sizes or APPEND compared", v)
	}
	for i := 0; i < 8; i++ {
		add(estimate.VerifiedDelivery, estimate.Loaded, 16400, 45*time.Millisecond)
	}
	snap, _ = m.Model(time.Second)
	v := CompareDeliveryDelay(snap.Paths[0], estimate.Upload, estimate.SizeLE24K, 8, time.Second, .1)
	if !v.Known || v.Inflation != 15*time.Millisecond {
		t.Fatal(v)
	}
	snap, _ = m.Model(5 * time.Second)
	if v := CompareDeliveryDelay(snap.Paths[0], estimate.Upload, estimate.SizeLE24K, 8, time.Second, .1); v.Known {
		t.Fatal("stale", v)
	}
}

func representative(c estimate.SizeClass) uint64 {
	switch c {
	case estimate.SizeLE24K:
		return 16546
	case estimate.SizeLE96K:
		return 65698
	default:
		return 0
	}
}
func TestWithinBucketSizeChange(t *testing.T) {
	c, _ := estimate.NewCapacity(1, 1, 3*time.Second, 250*time.Millisecond, time.Second)
	s := estimate.CounterSample{Generation: 1}
	fold := func() {
		if ok, e := c.Fold(s); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	fold()
	s.At = time.Second
	s.Busy = true
	s.Totals.DeliveredBytes = 65536
	s.Totals.WireBytes = 70000
	s.Totals.Completed[estimate.SizeLE24K] = 4
	s.Totals.CompletedLiteralBytes[estimate.SizeLE24K] = 4 * 16546
	fold()
	a, _ := c.Model(s.At)
	s.At = 2 * time.Second
	s.Totals.DeliveredBytes += 32768
	s.Totals.WireBytes += 40000
	s.Totals.Completed[estimate.SizeLE24K] += 4
	s.Totals.CompletedLiteralBytes[estimate.SizeLE24K] += 4 * 10000
	fold()
	b, _ := c.Model(s.At)
	v := CompareCapacity(a, b, 0, estimate.Upload, 2*time.Second, 4, .1, .1)
	if v.Verdict != WorkloadChanged || v.MixDistance != 0 || v.MeanSizeDistance < .39 {
		t.Fatal(v)
	}
}

func TestCapacityComparisonRequiresFreshDistinctEpochWindows(t *testing.T) {
	c, _ := estimate.NewCapacity(1, 1, 3*time.Second, 250*time.Millisecond, time.Second)
	s := estimate.CounterSample{Generation: 1}
	fold := func() {
		if ok, e := c.Fold(s); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	fold()
	s.At = time.Second
	s.Busy = true
	s.Totals.DeliveredBytes = 65536
	s.Totals.WireBytes = 70000
	s.Totals.Completed[estimate.SizeLE24K] = 4
	s.Totals.CompletedLiteralBytes[estimate.SizeLE24K] = 4 * 16546
	fold()
	a, _ := c.Model(s.At)
	check := func(x, y estimate.CapacityModel) {
		if v := CompareCapacity(x, y, 0, estimate.Upload, time.Second, 4, .1, .1); v.Verdict != Insufficient {
			t.Fatal(v)
		}
	}
	check(a, a)
	s.At = 2 * time.Second
	s.Totals.DeliveredBytes *= 2
	s.Totals.WireBytes *= 2
	s.Totals.Completed[estimate.SizeLE24K] *= 2
	s.Totals.CompletedLiteralBytes[estimate.SizeLE24K] *= 2
	fold()
	b, _ := c.Model(s.At)
	b.Generation = 2
	check(a, b)
	b.Generation = 1
	b.Paths[0][estimate.Upload].Observed.Age = 2 * time.Second
	check(a, b)
}

func TestDelayComparisonRejectsWithinBucketShift(t *testing.T) {
	m, _ := estimate.NewTiming(1, 1, 3*time.Second)
	for i := 1; i <= 16; i++ {
		o := estimate.Observation{Generation: 1, Sequence: uint64(i), Direction: estimate.Upload, Kind: estimate.VerifiedDelivery, Phase: estimate.Idle, At: time.Second, Duration: 30 * time.Millisecond, LiteralBytes: 10000}
		if i > 8 {
			o.Phase = estimate.Loaded
			o.Duration = 80 * time.Millisecond
			o.LiteralBytes = 23000
		}
		if ok, e := m.Fold(o); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	snap, _ := m.Model(time.Second)
	v := CompareDeliveryDelay(snap.Paths[0], estimate.Upload, estimate.SizeLE24K, 8, time.Second, .1)
	if v.Known {
		t.Fatal("size shift treated as delay inflation", v)
	}
}
