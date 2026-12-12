package estimate

import (
	"testing"
	"time"
)

func TestNetworkModelCombinedEpochAndClock(t *testing.T) {
	e, err := NewEstimator(1, 1, 3*time.Second, 250*time.Millisecond, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	o := observation(1)
	o.LiteralBytes = 16400
	if ok, err := e.Fold(o); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, s := range []CounterSample{sampleAt(0, 0, 0, false), sampleAt(time.Second, 65536, 70000, true)} {
		if ok, err := e.FoldCounters(s); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if _, err := e.Model(750 * time.Millisecond); err == nil {
		t.Fatal("partial snapshot accepted")
	}
	if e.timing.lastModel != 0 || e.capacity.lastModel != 0 {
		t.Fatal("failed snapshot advanced clock")
	}
	m, err := e.Model(time.Second)
	if err != nil || m.Generation != 1 || m.Timing.Generation != 1 || m.Capacity.Generation != 1 || m.Timing.Paths[0].BySize[Upload][VerifiedDelivery][SizeLE24K][Loaded].Count != 1 || m.Capacity.Paths[0][Upload].Observed.UsefulBPS != 524288 {
		t.Fatal(err, m.Generation)
	}
	if err := e.Reset(2); err != nil {
		t.Fatal(err)
	}
	if ok, err := e.Fold(o); ok || err != nil {
		t.Fatal("old timing", ok, err)
	}
	if ok, err := e.FoldCounters(sampleAt(time.Second, 65536, 70000, true)); ok || err != nil {
		t.Fatal("old counters", ok, err)
	}
	m, err = e.Model(0)
	if err != nil || m.Generation != 2 || m.Timing.Generation != 2 || m.Capacity.Generation != 2 || m.Capacity.Paths[0][Upload].Observed.State != Unknown || m.Timing.Paths[0].BySize[Upload][VerifiedDelivery][SizeLE24K][Loaded].State != Unknown {
		t.Fatal(err, m.Generation)
	}
	if err := e.Reset(2); err == nil {
		t.Fatal("epoch reuse")
	}
}
func TestNetworkModelInvalidConfiguration(t *testing.T) {
	if e, err := NewEstimator(1, 1, time.Second, time.Second, 2*time.Second); e != nil || err == nil {
		t.Fatal("bad config accepted")
	}
}
