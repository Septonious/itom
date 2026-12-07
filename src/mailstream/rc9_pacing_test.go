package mailstream

import (
	"testing"
	"time"
)

func TestRC9MeasuredHomeBurstSurvivesRateThresholdCliff(t *testing.T) {
	now := time.Now()
	w := deliveryWindow{adaptive: true, limit: 14_192_521, rate: 16_000_000, base: 136 * time.Millisecond, saturatedBase: 200 * time.Millisecond, controlBase: 114 * time.Millisecond, last: now}
	// Train through the same receipt-driven estimator path used by live DATA.
	w.start = now.Add(-time.Second)
	w.acked = 16_000_000
	w.delivered(0, 200*time.Millisecond, now, true)
	if !w.pacer.homeQualified {
		t.Fatal("fast measured burst did not latch")
	}
	w.rate = 5_185_253 // exact RC8 field sample, 13.53 MiB flight
	w.limit = 14_192_521
	if rate, _ := w.pacingDecision(now); rate <= 0 || rate > rc5HomePacingCeiling {
		t.Fatal("pacing cliff", rate)
	}
	if ceiling := w.allowance(); ceiling != 3_750_000 {
		t.Fatal("unsafe generic flight reopened", ceiling)
	}
	w.bulkFlight = 0
	w.sent(32<<10, now.Add(5*time.Second), true)
	if w.pacer.homeQualified || w.homeBudgetActive() || w.pacingRate(now.Add(5*time.Second)) != 0 {
		t.Fatal("qualification leaked across idle boundary")
	}
}

func TestRC9NeverPacesAnUnqualifiedSlowPathAtHomeFloor(t *testing.T) {
	now := time.Now()
	w := deliveryWindow{adaptive: true, limit: 8 << 20, rate: 2_000_000, base: 200 * time.Millisecond, saturatedBase: 200 * time.Millisecond, controlBase: 114 * time.Millisecond}
	if w.homeBudgetActive() || w.allowance() != 8<<20 || w.pacingRate(now) != 0 {
		t.Fatal("slow path incorrectly qualified")
	}
}
