package mailstream

import (
	"testing"
	"time"
)

func TestSlowPublicationRequiresDeliveryEvidence(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, last: now, rate: 380000, limit: 2 << 20,
		saturatedBase: 425 * time.Millisecond, bulkRTT: 510 * time.Millisecond}
	const floor = 4*maxPayload + 1024
	if got := w.publicationAllowanceAt(now); got != floor {
		t.Fatalf("slow publication %d, want %d", got, floor)
	}
	if w.allowanceAt(now) != w.limit {
		t.Fatal("changed the delivery estimate")
	}
	w.rate = 1_000_000
	if got := w.publicationAllowanceAt(now); got != 650_000 {
		t.Fatalf("bad byte rate conversion: %d", got)
	}
	for _, change := range []func(*deliveryWindow){
		func(x *deliveryWindow) { x.rate = 0 },
		func(x *deliveryWindow) { x.rate = 1_700_000 },
		func(x *deliveryWindow) { x.saturatedBase = 375 * time.Millisecond },
		func(x *deliveryWindow) { x.bulkRTT = 379 * time.Millisecond },
		func(x *deliveryWindow) { x.adaptive = false },
		func(x *deliveryWindow) { x.newBulkEpoch = true },
		func(x *deliveryWindow) { x.limit = 200_000 },
	} {
		x := w
		change(&x)
		if got, want := x.publicationAllowanceAt(now), x.allowanceAt(now); got != want {
			t.Errorf("got %d want %d for rate %.0f and RTT %v", got, want, x.rate, x.bulkRTT)
		}
	}
	if got := w.publicationAllowanceAt(now.Add(5 * time.Second)); got != initialDeliveryWindow {
		t.Fatalf("carried limit into fresh epoch: %d", got)
	}
}

func TestSlowPublicationPacing(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, last: now, rate: 380000, saturatedBase: 425 * time.Millisecond, bulkRTT: 510 * time.Millisecond}
	rate := w.pacingRate(now)
	if rate != w.rate*1.28 {
		t.Fatal(rate)
	}
	const full = maxPayload + headerSize + 16
	if !w.pacer.ready(full, rate, now) {
		t.Fatal("no progress on framed record")
	}
	w.pacer.admitted(full)
	if w.pacer.ready(full, rate, now.Add(time.Millisecond)) {
		t.Fatal("compressed receipt released two full records")
	}
	if !w.pacer.ready(full, rate, now.Add(150*time.Millisecond)) {
		t.Fatal("timed publication stalled")
	}
	w.pacer.guarded = true
	w.controlSlowUntil = now.Add(time.Second)
	if w.pacingRate(now) > w.rate {
		t.Fatal("overrode an existing guard")
	}
}
