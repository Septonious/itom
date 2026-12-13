package estimate

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func filledEstimator(t testing.TB, paths int, dense bool) *Estimator {
	t.Helper()
	e, err := NewEstimator(1, paths, 3*time.Second, 250*time.Millisecond, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !dense {
		return e
	}
	sizes := [sizeClasses]uint64{0, 1024, 5000, 20000, 40000, 65536, 128000}
	for p := range paths {
		for d := Direction(0); d < directions; d++ {
			for _, s := range []CounterSample{sampleAt(0, 0, 0, false), sampleAt(time.Second, 65536, 70000, true)} {
				s.Path, s.Direction = p, d
				if ok, err := e.FoldCounters(s); !ok || err != nil {
					t.Fatal(ok, err)
				}
			}
			for k := Kind(0); k < kinds; k++ {
				for i := range 2 * history {
					o := observation(uint64(i + 1))
					o.Direction, o.Kind, o.Phase, o.Path = d, k, Phase(i%2), p
					o.LiteralBytes = sizes[(i/2)%len(sizes)]
					o.Duration += time.Duration((i*11+p)%83) * time.Millisecond
					if i%17 == 0 {
						o.Outcome, o.Duration = Timeout, 0
					} else if i%31 == 0 {
						o.Outcome, o.Duration = Ambiguous, 0
					}
					if ok, err := e.Fold(o); !ok || err != nil {
						t.Fatal(ok, err)
					}
				}
			}
		}
	}
	return e
}

func TestModelIntoReuse(t *testing.T) {
	var dst NetworkModel
	for _, n := range []int{8, 8, 1, 15, 1} {
		e := filledEstimator(t, n, true)
		for _, at := range []time.Duration{time.Second, 3500 * time.Millisecond, 3500*time.Millisecond + 1, 5 * time.Second} {
			want, err := e.Model(at)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.ModelInto(at, &dst); err != nil || !reflect.DeepEqual(dst, want) {
				t.Fatal("model mismatch", at, err)
			}
			if &want.Capacity.Paths[0] == &dst.Capacity.Paths[0] || &want.Timing.Paths[0] == &dst.Timing.Paths[0] {
				t.Fatal("independent models alias")
			}
			if err := e.ModelInto(at-1, &dst); err != ErrObservation || !reflect.DeepEqual(dst, want) {
				t.Fatal("bad clock changed output")
			}
			// Overwrite query results as an independent consumer might.
			dst.Timing.Paths[n-1].BySize[Download][ReadCompletion][SizeGT96K][Loaded].Count = 555
			dst.Capacity.Paths[0][Upload].Window = 333
		}
		if err := e.Reset(2); err != nil {
			t.Fatal(err)
		}
		if err := e.ModelInto(time.Second, nil); err != ErrObservation || e.timing.lastModel != 0 || e.capacity.lastModel != 0 {
			t.Fatal("nil output advanced clock")
		}
		if err := e.ModelInto(0, &dst); err != nil || dst.Generation != 2 || dst.Timing.Generation != 2 || dst.Capacity.Generation != 2 || dst.At != 0 {
			t.Fatal("stale generation", err)
		}
		for i := range n {
			if dst.Timing.Paths[i] != (PathTiming{}) || dst.Capacity.Paths[i] != ([directions]CapacityPath{}) {
				t.Fatal("stale evidence after reset", i)
			}
		}
	}
}

func TestModelIntoNoAllocations(t *testing.T) {
	e := filledEstimator(t, 8, true)
	var dst NetworkModel
	if n := testing.AllocsPerRun(20, func() {
		if err := e.ModelInto(time.Second, &dst); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatal("steady allocations", n)
	}
}

func BenchmarkNetworkModel(b *testing.B) {
	for _, dense := range []bool{false, true} {
		for _, n := range []int{1, 8, 15} {
			e := filledEstimator(b, n, dense)
			for _, reuse := range []bool{false, true} {
				b.Run(fmt.Sprintf("dense=%t/paths=%d/reuse=%t", dense, n, reuse), func(b *testing.B) {
					dst, err := e.Model(time.Second)
					if err != nil {
						b.Fatal(err)
					}
					b.ReportAllocs()
					for b.Loop() {
						if reuse {
							err = e.ModelInto(time.Second, &dst)
						} else {
							dst, err = e.Model(time.Second)
						}
						if err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		}
	}
}
