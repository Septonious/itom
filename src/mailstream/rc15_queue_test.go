package mailstream

import (
	"testing"
	"time"
)

func TestRC15RelativeQueueGuard(t *testing.T) {
	now := time.Unix(100, 0)
	baseline := deliveryWindow{adaptive: true, rate: 5_000_000, limit: 8 << 20, bulkFlight: 6 << 20, base: 220 * time.Millisecond, saturatedBase: 450 * time.Millisecond, bulkRTT: 850 * time.Millisecond, controlBase: 210 * time.Millisecond, last: now}
	w := baseline
	w.observeInteractive(476*time.Millisecond, now)
	if w.pacer.guarded || w.allowance() != baseline.limit {
		t.Fatal("isolated sample clamped")
	}
	w.observeInteractive(480*time.Millisecond, now.Add(200*time.Millisecond))
	if !w.pacer.guarded || w.allowance() > 2_750_000 || w.pacingRate(now.Add(200*time.Millisecond)) != w.rate {
		t.Fatalf("shared mobile queue not bounded: %d %v", w.allowance(), w.pacer.guarded)
	}
	w = baseline
	w.bulkRTT = 500 * time.Millisecond
	w.observeInteractive(480*time.Millisecond, now)
	w.observeInteractive(480*time.Millisecond, now.Add(time.Second))
	if w.pacer.guarded {
		t.Fatal("control-only tail clamped")
	}
	w = baseline
	w.controlBase = 400 * time.Millisecond
	w.observeInteractive(470*time.Millisecond, now)
	w.observeInteractive(480*time.Millisecond, now.Add(time.Second))
	if w.pacer.guarded {
		t.Fatal("healthy high-base carrier clamped")
	}
	w = baseline
	w.observeInteractive(480*time.Millisecond, now)
	w.observeInteractive(480*time.Millisecond, now.Add(10*time.Millisecond))
	if w.pacer.guarded {
		t.Fatal("compressed samples counted twice")
	}
}
