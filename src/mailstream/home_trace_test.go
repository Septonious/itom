package mailstream

import (
	"testing"
	"time"
)

// RC3 home download, encrypted exit, seconds from the first phone event.
// Replay each observed server state independently. These two-second
// snapshots cannot reconstruct the intervening per-packet receipt order.
func TestHomeRC3FlightReplay(t *testing.T) {
	for _, r := range []struct {
		ms, rate, base, full, data, controlMin, control, oldLimit, inFlight int
	}{
		{28840, 0, 204, 0, 282, 147, 470, 641685, 640859},
		{30840, 2230625, 196, 575, 360, 147, 244, 1672968, 886328},
		{32840, 5121090, 191, 575, 288, 141, 192, 8449798, 1870505},
		{34840, 392644, 191, 325, 345, 141, 191, 524288, 1294943},
		{36840, 10819641, 174, 325, 272, 141, 214, 5409820, 4023075},
		{38840, 15193497, 168, 325, 334, 141, 255, 17472522, 5640996},
		{40840, 21921498, 168, 325, 399, 141, 235, 25209722, 11520320},
		{42840, 13050413, 168, 325, 975, 137, 208, 6525206, 21863741},
		{44840, 19332910, 168, 325, 503, 137, 231, 9666455, 0},
	} {
		ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
		now := time.Unix(100, 0).Add(ms(r.ms))
		w := deliveryWindow{adaptive: true, rate: float64(r.rate), base: ms(r.base), saturatedBase: ms(r.full), bulkRTT: ms(r.data),
			controlBase: ms(r.controlMin), controlRTT: ms(r.control), controlAt: now, limit: r.oldLimit, bulkFlight: r.inFlight, flight: r.inFlight, last: now}
		w.checkLongFlight(now)
		got := w.publicationAllowanceAt(now)
		t.Logf("t=%d ms observed flight=%d old=%d proposed=%d", r.ms, r.inFlight, r.oldLimit, got)
		if got > r.oldLimit || w.bulkFlight != r.inFlight {
			t.Error("grant expansion or debt erased")
		}
		if r.rate >= 10_000_000 && got > r.rate*(r.full+100)/1000 {
			t.Errorf("t=%d high rate permits more than one full round plus 100 ms", r.ms)
		}
		if r.rate < 8_000_000 && got != r.oldLimit {
			t.Error("slow discovery changed")
		}
	}
}

func TestHomeLongRoundOnlyRestrictsMeasuredFlight(t *testing.T) {
	w := deliveryWindow{adaptive: true, rate: 20e6, base: 170 * time.Millisecond, controlBase: 140 * time.Millisecond, saturatedBase: 325 * time.Millisecond, limit: 24 << 20}
	now := time.Unix(100, 0)
	w.bulkRTT = 340 * time.Millisecond
	w.observeInteractive(140*time.Millisecond, now)
	if w.longFlightBound || w.allowance() != w.limit {
		t.Fatal("healthy CONTROL mistaken for a shared queue")
	}
	w.observeInteractive(210*time.Millisecond, now.Add(time.Second))
	if w.homeBudgetActive() || w.homePacingCeiling(27e6) != 27e6 {
		t.Fatal("long round enabled home probe")
	}
	if w.allowance() != 8500000 {
		t.Fatal(w.allowance())
	}
	for _, clear := range []func(*deliveryWindow){
		func(x *deliveryWindow) { x.controlBase = 0 },
		func(x *deliveryWindow) { x.adaptive = false },
		func(x *deliveryWindow) { x.rate = 0 },
		func(x *deliveryWindow) { x.saturatedBase = 0 },
	} {
		x := w
		clear(&x)
		if x.allowance() != x.limit {
			t.Fatal("unknown, slow or nonadaptive path changed")
		}
	}
	w.limit = initialDeliveryWindow
	if w.allowance() != initialDeliveryWindow {
		t.Fatal("cold flight increased")
	}
}

// A rate drop through the discovery threshold must not relax a previously
// earned queue bound, even if the negotiated grant has not changed.
func TestHomeRateDropKeepsFlightBoundUntilIdle(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, base: 170 * time.Millisecond, controlBase: 140 * time.Millisecond, saturatedBase: 325 * time.Millisecond,
		limit: 24 << 20, rate: 11e6, flight: 5 << 20, bulkFlight: 5 << 20, bulkRTT: 320 * time.Millisecond, last: now, start: now.Add(-time.Second), acked: 11_000_000 - 1024}
	w.observeInteractive(210*time.Millisecond, now)
	w.delivered(1024, 325*time.Millisecond, now, true)
	atPeak := w.allowance()
	if atPeak != 4675000 {
		t.Fatal(atPeak, w.rate)
	}
	for _, rate := range []float64{9999999, 6e6, 2e6, 300000} {
		w.rate = rate
		if got := w.allowance(); got > atPeak || got > max(initialDeliveryWindow, int(rate*.425)) {
			t.Fatalf("rate %.0f reopened %d from %d", rate, got, atPeak)
		}
	}
	w.bulkFlight, w.flight = 0, 0
	w.sent(32768, now.Add(3*time.Second), true)
	w.delivered(32768, 180*time.Millisecond, now.Add(3200*time.Millisecond), true)
	w.saturatedBase = 325 * time.Millisecond
	w.rate, w.limit = 5e6, 6<<20
	if got := w.allowance(); got != w.limit {
		t.Fatalf("inherited old burst queue bound %d", got)
	}
}
