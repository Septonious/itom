package mailstream

import (
	"testing"
	"time"
)

func TestDirectionAdmission(t *testing.T) {
	now := time.Now()
	d := directionCapacity{limit: 2, maximum: 4}
	d.update(now, 0, false)
	step := func(total uint64, demand bool, delay time.Duration) {
		now = now.Add(time.Second)
		d.observeDelay(delay)
		d.update(now, total, demand)
	}
	step(1000, false, 100*time.Millisecond)
	if d.limit != 2 {
		t.Fatal("idle growth")
	}
	step(2000, true, 120*time.Millisecond)
	if d.limit != 3 || !d.trial {
		t.Fatal("no capacity trial")
	}
	step(3500, true, 126*time.Millisecond)
	if d.limit != 3 || d.trial {
		t.Fatal("healthy trial dropped")
	}
	step(5000, true, 120*time.Millisecond)
	step(7000, true, 260*time.Millisecond)
	if d.limit != 3 || d.trial {
		t.Fatal("retained trial with excessive delay")
	}
	step(7000, true, 0)
	if d.limit != 3 {
		t.Fatal("one delayed credit window reduced capacity")
	}
	step(7000, true, 0)
	if d.limit != 2 {
		t.Fatal("stalled worker admission")
	}
}
func TestNewTransportTLSIMAPDuplex(t *testing.T) {
	tune := compactDefaultTuning()
	tune.useCurrentRuntime = true
	runCompactCarrier(t, tune, 1<<20, 2*time.Millisecond, true, 3, "duplex")
}
