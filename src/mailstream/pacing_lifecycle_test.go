package mailstream

import (
	"testing"
	"time"
)

func TestPacingOnlyFollowsObservedCongestionUntilBulkIdle(t *testing.T) {
	now := time.Now()
	w := deliveryWindow{adaptive: true, rate: 1 << 20, base: 200 * time.Millisecond, saturatedBase: 300 * time.Millisecond, bulkRTT: 2 * time.Second, last: now, limit: 8 << 20, controlBase: 200 * time.Millisecond}
	if w.pacingRate(now) != 0 {
		t.Fatal("slow DATA alone enabled pacing on a quiet shared path")
	}
	w.observeInteractive(900*time.Millisecond, now)
	if w.pacingRate(now) == 0 || w.pacingRate(now.Add(5*time.Second)) == 0 {
		t.Fatal("observed congested burst stopped smoothing before bulk idle")
	}
	// Preserve the original controller's learned repeat allowance. Only the
	// pacing decision ends at the existing idle boundary.
	w.limit = 8 << 20
	w.sent(32<<10, now.Add(5*time.Second), true)
	if w.pacingRate(now.Add(5*time.Second)) != 0 || w.allowance() != 8<<20 {
		t.Fatal("new quiet burst inherited pacing or lost its learned allowance")
	}
}

// Expiring the short control alarm is not proof that the current busy burst
// recovered. ACK-clocked growth must remain inside the measured envelope.
func TestGuardedFlightEnvelopePersistsUntilIdle(t *testing.T) {
	now := time.Now()
	w := deliveryWindow{adaptive: true, rate: 1 << 20, limit: 8 << 20,
		base: 200 * time.Millisecond, saturatedBase: 300 * time.Millisecond,
		controlBase: 100 * time.Millisecond, bulkRTT: time.Second,
		bulkFlight: initialDeliveryWindow, last: now}
	w.observeInteractive(900*time.Millisecond, now)
	if !w.pacer.guarded {
		t.Fatal("fixture did not arm guard")
	}
	// Emulate the ACK-clock regrowing its internal raw allowance.
	w.limit = 8 << 20
	cap := int(w.rate * .75)
	if got := w.allowanceAt(now.Add(3*time.Second)); got != cap {
		t.Fatalf("alarm expiry refilled guarded flight: got=%d want=%d", got, cap)
	}
	// Bounded home and mobile retain their independent policies.
	w.boundedHomePacing = true
	if got := w.allowanceAt(now.Add(3*time.Second)); got != desktopDeliveryWindow {
		t.Fatalf("legacy guard overrode home policy: %d", got)
	}
	w.mobile.enabled = true
	want := w.mobile.window(w.base, w.saturatedBase, now)
	if got := w.allowanceAt(now); got != want {
		t.Fatalf("legacy guard overrode mobile: %d != %d", got, want)
	}
	w.mobile.enabled, w.boundedHomePacing = false, false
	w.bulkFlight = 0
	w.sent(32<<10, now.Add(5*time.Second), true)
	if w.pacer.guarded || w.allowanceAt(now.Add(5*time.Second)) != 8<<20 {
		t.Fatal("idle burst failed to release measured guard")
	}
}
