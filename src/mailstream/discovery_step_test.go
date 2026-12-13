package mailstream

import (
	"testing"
	"time"
)

func TestHomeConfirmedDiscoveryStep(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 16e6, controlBase: 60 * time.Millisecond, controlRTT: 90 * time.Millisecond,
		controlAt: now, bulkSampleAt: now, bulkRTT: 180 * time.Millisecond, saturatedBase: 150 * time.Millisecond,
		homeProbe: homeProbeState{ceiling: 26.4e6, stepAt: now, raises: 1}}
	const base = 1.30
	if got := w.discoveryGain(now, base); got != 1.55 {
		t.Fatal(got)
	}
	if got := w.discoveryGain(now.Add(251*time.Millisecond), base); got != base {
		t.Fatal("extended discovery", got)
	}
	for name, change := range map[string]func(*deliveryWindow){
		"guard":       func(x *deliveryWindow) { x.pacer.guarded = true },
		"cut":         func(x *deliveryWindow) { x.homeProbe.ceiling = 24e6 },
		"stale ACK":   func(x *deliveryWindow) { x.controlAt = now.Add(-251 * time.Millisecond) },
		"old burst":   func(x *deliveryWindow) { x.homeProbe.stepAt = now.Add(-251 * time.Millisecond) },
		"backwards":   func(x *deliveryWindow) { x.homeProbe.stepAt = now.Add(time.Nanosecond) },
		"radio spike": func(x *deliveryWindow) { x.controlRTT = 105 * time.Millisecond },
		"DATA spike":  func(x *deliveryWindow) { x.bulkRTT = 201 * time.Millisecond },
		"stale bulk":  func(x *deliveryWindow) { x.bulkSampleAt = now.Add(-251 * time.Millisecond) },
		"unconfirmed": func(x *deliveryWindow) { x.homeProbe.raises = 0 },
		"queue":       func(x *deliveryWindow) { x.queueGuardUntil = now.Add(time.Second) },
		"radio":       func(x *deliveryWindow) { x.controlSlowUntil = now.Add(time.Second) },
	} {
		x := w
		change(&x)
		if got := x.discoveryGain(now, base); got != base {
			t.Errorf("%s gain = %v", name, got)
		}
	}
}
