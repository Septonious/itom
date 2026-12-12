package qualification

import (
	"reflect"
	"testing"
	"time"
)

func linkFixture(t *testing.T, phases []LinkPhase) *VirtualLink {
	t.Helper()
	s, _ := scenarioFixture(t, 17)
	s.Phases = phases
	v, e := NewVirtualLink(s)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestVirtualLinkSharedDirectionalCapacity(t *testing.T) {
	v := linkFixture(t, []LinkPhase{{At: 0, RawRTT: 20 * time.Millisecond, UpBPS: 8_000_000, DownBPS: 4_000_000}})
	a, e := v.Submit(1, 0, Up, 100000)
	if e != nil {
		t.Fatal(e)
	}
	b, e := v.Submit(2, 0, Up, 100000)
	if e != nil {
		t.Fatal(e)
	}
	c, e := v.Submit(3, 0, Down, 100000)
	if e != nil {
		t.Fatal(e)
	}
	if a.Serialized != 100*time.Millisecond || b.Start != a.Serialized || b.Serialized != 200*time.Millisecond || c.Start != 0 || c.Serialized != 200*time.Millisecond || a.Arrival != 110*time.Millisecond {
		t.Fatalf("%+v %+v %+v", a, b, c)
	}
}
func TestVirtualLinkCrossesRateChangeAndOutage(t *testing.T) {
	v := linkFixture(t, []LinkPhase{{At: 0, UpBPS: 8_000_000, DownBPS: 8_000_000}, {At: time.Second, UpBPS: 0, DownBPS: 0}, {At: 2 * time.Second, RawRTT: 40 * time.Millisecond, UpBPS: 4_000_000, DownBPS: 4_000_000}})
	r, e := v.Submit(1, 900*time.Millisecond, Up, 150000)
	if e != nil || r.Serialized != 2100*time.Millisecond || r.Arrival != 2120*time.Millisecond || r.Incomplete {
		t.Fatalf("%+v %v", r, e)
	}
	q, e := v.Submit(2, time.Second, Up, 100000)
	if e != nil || q.Start != r.Serialized || q.Serialized != 2300*time.Millisecond {
		t.Fatalf("%+v %v", q, e)
	}
}
func TestVirtualLinkDropsStillSpendCapacity(t *testing.T) {
	v := linkFixture(t, []LinkPhase{{At: 0, UpBPS: 8_000_000, DownBPS: 8_000_000, LossPPM: 1_000_000}})
	a, e := v.Submit(1, 0, Up, 100000)
	if e != nil || !a.Dropped {
		t.Fatal(a, e)
	}
	b, e := v.Submit(2, 0, Up, 100000)
	if e != nil || b.Start != a.Serialized || b.Serialized != 200*time.Millisecond {
		t.Fatal(b, e)
	}
}
func TestVirtualLinkDeterminismAndInputBounds(t *testing.T) {
	phases := []LinkPhase{{At: 0, UpBPS: 100_000_000, DownBPS: 100_000_000, LossPPM: 200000}}
	a, b := linkFixture(t, phases), linkFixture(t, phases)
	lost := 0
	for i := 1; i <= 200; i++ {
		x, e := a.Submit(uint64(i), 0, Up, 1000)
		if e != nil {
			t.Fatal(e)
		}
		y, e := b.Submit(uint64(i), 0, Up, 1000)
		if e != nil || !reflect.DeepEqual(x, y) {
			t.Fatal(x, y, e)
		}
		if x.Dropped {
			lost++
		}
	}
	if lost == 0 || lost == 200 {
		t.Fatal("fixture did not exercise both outcomes")
	}
	if _, e := a.Submit(200, 0, Up, 1); e == nil {
		t.Fatal("duplicate accepted")
	}
	if _, e := a.Submit(201, 0, Direction(4), 1); e == nil {
		t.Fatal("invalid direction accepted")
	}
	v := linkFixture(t, []LinkPhase{{At: 0, UpBPS: 0, DownBPS: 0}})
	r, e := v.Submit(1, 0, Up, 1)
	if e != nil || !r.Incomplete || r.Serialized != 4*time.Second {
		t.Fatal(r, e)
	}
}

func TestMatchedLossDrawAcrossDifferentQueues(t *testing.T) {
	phases := []LinkPhase{{At: 0, UpBPS: 8_000_000, DownBPS: 8_000_000, LossPPM: 500_000}}
	a, b := linkFixture(t, phases), linkFixture(t, phases)
	if _, err := b.SubmitKeyed(1, 0, 0, Up, 64); err == nil {
		t.Fatal("zero key accepted")
	}
	lost := 0
	for i := uint64(1); i <= 100; i++ {
		x, err := a.Submit(i, 0, Up, 64)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = b.SubmitKeyed(2*i-1, 1000+i, 0, Up, 1024); err != nil {
			t.Fatal(err)
		}
		y, err := b.SubmitKeyed(2*i, i, 0, Up, 64)
		if err != nil || y.Start <= x.Start || y.ID != 2*i || y.Dropped != x.Dropped {
			t.Fatal(x, y, err)
		}
		if x.Dropped {
			lost++
		}
	}
	if lost == 0 || lost == 100 {
		t.Fatal("missing outcome")
	}
	if _, err := b.SubmitKeyed(200, 201, 0, Up, 64); err == nil {
		t.Fatal("physical event ID reused")
	}
}
