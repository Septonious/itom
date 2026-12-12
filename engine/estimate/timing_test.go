package estimate

import (
	"testing"
	"time"
)

func newTestTiming(t *testing.T) *Timing {
	t.Helper()
	m, e := NewTiming(1, 2, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	return m
}
func record(t *testing.T, m *Timing, o Observation) {
	t.Helper()
	ok, e := m.Fold(o)
	if e != nil || !ok {
		t.Fatalf("observation rejected: %v %v", ok, e)
	}
}
func observation(seq uint64) Observation {
	return Observation{Generation: 1, Path: 0, Direction: Upload, Kind: VerifiedDelivery, Phase: Loaded, Sequence: seq, At: 500 * time.Millisecond, Duration: 30 * time.Millisecond, Outcome: Measured}
}
func TestTimingSeparatesOperationAndDelivery(t *testing.T) {
	m := newTestTiming(t)
	o := observation(1)
	o.Kind = AppendCompletion
	o.Duration = 73 * time.Millisecond
	record(t, m, o)
	o.Kind = ReadCompletion
	o.Duration = 6 * time.Millisecond
	record(t, m, o)
	o.Kind = VerifiedDelivery
	o.Duration = 194 * time.Millisecond
	record(t, m, o)
	o.Phase = Idle
	o.Sequence = 2
	o.Duration = 50 * time.Millisecond
	record(t, m, o)
	o.Direction = Download
	o.Phase = Loaded
	o.Duration = 287 * time.Millisecond
	record(t, m, o)
	snap, e := m.Model(time.Second)
	if e != nil {
		t.Fatal(e)
	}
	a := snap.Paths[0].Measurements
	for _, x := range []struct {
		d    Direction
		k    Kind
		p    Phase
		want time.Duration
	}{{Upload, AppendCompletion, Loaded, 73 * time.Millisecond}, {Upload, ReadCompletion, Loaded, 6 * time.Millisecond}, {Upload, VerifiedDelivery, Loaded, 194 * time.Millisecond}, {Upload, VerifiedDelivery, Idle, 50 * time.Millisecond}, {Download, VerifiedDelivery, Loaded, 287 * time.Millisecond}} {
		got := a[x.d][x.k][x.p]
		if got.Count != 1 || got.State != Fresh || got.Median != x.want {
			t.Fatalf("unexpected distribution: %+v", got)
		}
	}
	if snap.Paths[1].Measurements[Upload][VerifiedDelivery][Loaded].State != Unknown {
		t.Fatal("unobserved path reported known")
	}
}
func TestTimingDedupAndGeneration(t *testing.T) {
	m := newTestTiming(t)
	o := observation(5)
	record(t, m, o)
	o.Phase = Idle
	if ok, e := m.Fold(o); ok || e != nil {
		t.Fatal("duplicate accepted", e)
	}
	o.Sequence = 4
	record(t, m, o)
	o.Sequence = 1000
	record(t, m, o)
	o.Sequence = 5
	if ok, e := m.Fold(o); ok || e != nil {
		t.Fatal("evicted old sequence accepted", e)
	}
	if e := m.Reset(2); e != nil {
		t.Fatal(e)
	}
	if ok, e := m.Fold(o); ok || e != nil {
		t.Fatal("old generation accepted", e)
	}
	o.Generation = 3
	if ok, e := m.Fold(o); ok || e == nil {
		t.Fatal("future generation accepted")
	}
	if e := m.Reset(2); e == nil {
		t.Fatal("generation reuse accepted")
	}
	snap, e := m.Model(time.Second)
	if e != nil || snap.Generation != 2 || snap.Paths[0].Measurements[Upload][VerifiedDelivery][Idle].State != Unknown {
		t.Fatal("reset failed", e)
	}
	o.Generation = 2
	o.Sequence = 1
	record(t, m, o)
}
func TestTimingAmbiguityAndExpiry(t *testing.T) {
	m := newTestTiming(t)
	o := observation(1)
	record(t, m, o)
	o.Sequence = 2
	o.Outcome = Ambiguous
	o.Duration = 0
	o.At = 600 * time.Millisecond
	record(t, m, o)
	o.Sequence = 3
	o.Outcome = Timeout
	record(t, m, o)
	snap, e := m.Model(time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s := snap.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded]
	if s.Count != 1 || s.Ambiguous != 1 || s.Timeouts != 1 || s.Age != 500*time.Millisecond {
		t.Fatalf("bad evidence %+v", s)
	}
	if _, e = m.Model(599 * time.Millisecond); e == nil {
		t.Fatal("clock regression accepted")
	}
	snap, e = m.Model(1600 * time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	s = snap.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded]
	if s.State != Stale || s.Count != 0 || s.Timeouts != 1 || s.Ambiguous != 1 || s.Median != 0 {
		t.Fatalf("bad stale result %+v", s)
	}
}
func TestTimingBoundedHistoryAndPercentiles(t *testing.T) {
	m := newTestTiming(t)
	for i := 1; i <= 200; i++ {
		o := observation(uint64(i))
		o.Duration = time.Duration(i) * time.Millisecond
		record(t, m, o)
	}
	snap, e := m.Model(time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s := snap.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded]
	if s.Count != 128 || s.Min != 73*time.Millisecond || s.Median != 136*time.Millisecond || s.P95 != 194*time.Millisecond || s.P99 != 199*time.Millisecond || s.Max != 200*time.Millisecond {
		t.Fatalf("bad bounded percentiles %+v", s)
	}
	snap.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded] = Distribution{}
	again, e := m.Model(time.Second)
	if e != nil || again.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded] != s {
		t.Fatal("snapshot mutated estimator")
	}
}
func TestTimingRejectsInvalidObservations(t *testing.T) {
	m := newTestTiming(t)
	for _, mutate := range []func(*Observation){func(o *Observation) { o.Path = -1 }, func(o *Observation) { o.Path = 2 }, func(o *Observation) { o.Direction = directions }, func(o *Observation) { o.Kind = kinds }, func(o *Observation) { o.Phase = phases }, func(o *Observation) { o.Sequence = 0 }, func(o *Observation) { o.Duration = 0 }, func(o *Observation) { o.Duration = time.Second }, func(o *Observation) { o.At = -1 }, func(o *Observation) { o.Outcome = Timeout }, func(o *Observation) { o.Outcome = 255 }} {
		o := observation(1)
		mutate(&o)
		if ok, e := m.Fold(o); ok || e == nil {
			t.Fatalf("invalid accepted %+v", o)
		}
	}
	record(t, m, observation(1))
}
func TestTimingFoldDoesNotAllocate(t *testing.T) {
	m := newTestTiming(t)
	var seq uint64
	n := testing.AllocsPerRun(1000, func() {
		seq++
		o := observation(seq)
		ok, e := m.Fold(o)
		if e != nil || !ok {
			panic("fold failed")
		}
	})
	if n != 0 {
		t.Fatalf("%g allocations per Fold", n)
	}
}

func TestTimingCannotRewindSnapshotOrLosePriorMeasurement(t *testing.T) {
	m := newTestTiming(t)
	o := observation(1)
	record(t, m, o)
	if _, e := m.Model(2 * time.Second); e != nil {
		t.Fatal(e)
	}
	if _, e := m.Model(time.Second); e == nil {
		t.Fatal("snapshot clock rewind accepted")
	}
	o.Outcome = Timeout
	o.Duration = 0
	o.At = 2100 * time.Millisecond
	for i := 2; i <= history+1; i++ {
		o.Sequence = uint64(i)
		record(t, m, o)
	}
	snap, e := m.Model(2200 * time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	s := snap.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded]
	if s.State != Stale || s.Count != 0 || s.Timeouts != history || s.Age != 1700*time.Millisecond {
		t.Fatalf("lost prior measurement %+v", s)
	}
}
func TestTimingConstructorBounds(t *testing.T) {
	for _, x := range []struct {
		g   uint64
		p   int
		ttl time.Duration
	}{{0, 1, time.Second}, {1, 0, time.Second}, {1, maxPaths + 1, time.Second}, {1, 1, 0}} {
		if m, e := NewTiming(x.g, x.p, x.ttl); m != nil || e == nil {
			t.Fatal("invalid timing config accepted")
		}
	}
}

func TestAgeMatchesRetainedSamplesAfterOutOfOrderEviction(t *testing.T) {
	m := newTestTiming(t)
	newest := observation(1)
	newest.At = time.Second
	record(t, m, newest)
	// Older callbacks arrive late and overwrite the first arrival.
	for seq := 2; seq <= history+1; seq++ {
		record(t, m, observation(uint64(seq)))
	}
	snap, err := m.Model(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	d := snap.Paths[0].Measurements[Upload][VerifiedDelivery][Loaded]
	if d.Count != history || d.Age != 500*time.Millisecond {
		t.Fatalf("age describes an evicted sample: %+v", d)
	}
}
