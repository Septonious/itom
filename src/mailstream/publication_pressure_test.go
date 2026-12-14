package mailstream

import (
	"testing"
	"time"
)

func TestPublicationGuardNeedsTwoCurrentClocks(t *testing.T) {
	const ms = time.Millisecond
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 4_000_000, base: 180 * ms, saturatedBase: 325 * ms,
		controlBase: 160 * ms, controlRTT: 320 * ms, controlAt: now, bulkSampleAt: now, bulkRTT: 500 * ms,
		limit: 4 << 20, last: now, flight: 2 << 20, bulkFlight: 2 << 20}
	before := w
	if got := w.publicationAllowanceAt(now); got != 1_500_000 {
		t.Fatalf("got %d, want one measured round plus 50 ms", got)
	}
	if w != before {
		t.Fatal("temporary limit changed delivery state or outstanding debt")
	}
	for name, change := range map[string]func(*deliveryWindow){
		"control expired":   func(x *deliveryWindow) { x.controlAt = now.Add(-751 * ms) },
		"data expired":      func(x *deliveryWindow) { x.bulkSampleAt = now.Add(-751 * ms) },
		"control future":    func(x *deliveryWindow) { x.controlAt = now.Add(ms) },
		"data future":       func(x *deliveryWindow) { x.bulkSampleAt = now.Add(ms) },
		"no control floor":  func(x *deliveryWindow) { x.controlBase = 0 },
		"no saturated data": func(x *deliveryWindow) { x.saturatedBase = 0 },
		"control alone":     func(x *deliveryWindow) { x.bulkRTT = 375 * ms },
		"data alone":        func(x *deliveryWindow) { x.controlRTT = 240 * ms },
		"unmeasured":        func(x *deliveryWindow) { x.rate = 0 },
		"static":            func(x *deliveryWindow) { x.adaptive = false },
		"already smaller":   func(x *deliveryWindow) { x.limit = 900_000 },
		"cold":              func(x *deliveryWindow) { x.newBulkEpoch = true },
	} {
		x := w
		change(&x)
		if got, want := x.publicationAllowanceAt(now), x.allowanceAt(now); got != want {
			t.Errorf("%s got %d want %d", name, got, want)
		}
	}
	if got := w.publicationAllowanceAt(now.Add(751 * ms)); got != w.limit {
		t.Fatalf("stuck at %d with no new receipts", got)
	}
}

func TestSlowPublicationGuardKeepsRecordFloorAndSlowReader(t *testing.T) {
	const ms = time.Millisecond
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 1_000_000, base: 350 * ms, saturatedBase: 525 * ms,
		controlBase: 160 * ms, controlRTT: 320 * ms, controlAt: now, bulkSampleAt: now, bulkRTT: 575 * ms,
		limit: 2 << 20, last: now, flight: 1 << 20, bulkFlight: 1 << 20}
	if got := w.publicationAllowanceAt(now); got != 500_000 {
		t.Fatal(got)
	}
	for _, minimum := range []time.Duration{0, 401 * ms, 525 * ms} {
		x := w
		x.base = minimum
		if got := x.publicationAllowanceAt(now); got != 650_000 {
			t.Fatalf("baseline %s constrained to %d", minimum, got)
		}
	}
	w.rate = 400_000
	if got := w.publicationAllowanceAt(now); got != 4*maxPayload+1024 {
		t.Fatalf("lost record floor %d", got)
	}
}

func TestSlowPublicationGuardColdControl(t *testing.T) {
	const ms = time.Millisecond
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 1_000_000, base: 350 * ms, saturatedBase: 525 * ms,
		controlBase: 310 * ms, controlRTT: 321 * ms, controlAt: now, bulkSampleAt: now, bulkRTT: 575 * ms,
		limit: 2 << 20, last: now, flight: 1 << 20, bulkFlight: 1 << 20}
	if got := w.publicationAllowanceAt(now); got != 500_000 {
		t.Fatal("cold control minimum masked slow DATA", got)
	}
	for name, change := range map[string]func(*deliveryWindow){
		"below trigger": func(x *deliveryWindow) { x.controlRTT = 320 * ms },
		"no control":    func(x *deliveryWindow) { x.controlAt = time.Time{} },
		"stale data":    func(x *deliveryWindow) { x.bulkSampleAt = now.Add(-time.Second) },
		"no rise":       func(x *deliveryWindow) { x.bulkRTT = 400 * ms },
	} {
		x := w
		change(&x)
		if got := x.publicationAllowanceAt(now); got != 650_000 {
			t.Errorf("%s unexpected limit %d", name, got)
		}
	}
}

func TestDeliveryQueueUsesMeasuredRound(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []struct{ base, full, horizon time.Duration }{
		{120 * ms, 150 * ms, 300 * ms}, {200 * ms, 375 * ms, 425 * ms}, {400 * ms, 375 * ms, 450 * ms}, {1100 * ms, 1200 * ms, time.Second},
	} {
		w := deliveryWindow{base: tc.base, saturatedBase: tc.full}
		if got := w.relativeHorizon(); got != tc.horizon {
			t.Errorf("base %v full %v got %v", tc.base, tc.full, got)
		}
	}
}

func TestGuardedPacingBurstCapacity(t *testing.T) {
	for _, tc := range []struct {
		guard   bool
		rate    float64
		records int
	}{
		{true, 1_899_999, 1}, {true, 1_900_000, 2}, {true, 4_000_000, 2}, {true, 5_999_999, 2},
		{true, 6_000_000, 3}, {false, 4_000_000, maxBulkMailPlain / maxWire},
	} {
		now := time.Unix(100, 0)
		p := bulkPacer{guarded: tc.guard}
		for i := 0; i < tc.records; i++ {
			if !p.ready(maxWire, tc.rate, now) {
				t.Fatalf("%+v stopped on record %d", tc, i)
			}
			p.admitted(maxWire)
		}
		if p.ready(maxWire, tc.rate, now) {
			t.Fatalf("%+v allowed an extra record", tc)
		}
		if !p.ready(maxWire, tc.rate, now.Add(time.Second)) {
			t.Fatalf("%+v failed to resume", tc)
		}
	}
}

func TestQueueHorizonNeedsTwoMeasuredMinima(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []struct{ bulk, control, full, want int }{
		{0, 70, 200, 300}, {90, 0, 200, 300}, {90, 70, 200, 500}, {70, 90, 200, 500},
		{100, 100, 200, 500}, {150, 90, 200, 400}, {90, 150, 200, 400},
		{190, 190, 300, 350}, {200, 100, 215, 300}, {100, 200, 215, 300}, {250, 250, 475, 525},
	} {
		w := deliveryWindow{base: time.Duration(tc.bulk) * ms, controlBase: time.Duration(tc.control) * ms, saturatedBase: time.Duration(tc.full) * ms}
		if got := w.queueHorizon(); got != time.Duration(tc.want)*ms {
			t.Errorf("%+v got %v", tc, got)
		}
	}
}
