package mailstream

import (
	"testing"
	"time"
)

func TestRC5HomeBudgetOnlyCapsMeasuredFastFlight(t *testing.T) {
	w := deliveryWindow{adaptive: true, limit: 20 << 20, rate: 24_000_000, base: 160 * time.Millisecond, saturatedBase: 200 * time.Millisecond}
	if got := w.allowance(); got != 4_800_000 {
		t.Fatal("wrong measured flight ceiling", got)
	}
	if got := w.homePacingCeiling(30_000_000); got != 16_000_000 {
		t.Fatal("wrong pacing ceiling", got)
	}
	w.limit = 1 << 20
	if w.allowance() != 1<<20 {
		t.Fatal("controller expanded grant")
	}
	w.limit = 20 << 20
	w.saturatedBase = 500 * time.Millisecond
	if w.allowance() != 20<<20 || w.homePacingCeiling(30_000_000) != 30_000_000 {
		t.Fatal("slow bearer affected")
	}
	w.saturatedBase = 0
	if w.allowance() != 20<<20 {
		t.Fatal("unmeasured bearer affected")
	}
	w.saturatedBase = 200 * time.Millisecond
	w.rate = 2_000_000
	if w.allowance() != 20<<20 || w.homePacingCeiling(2_000_000) != 2_000_000 {
		t.Fatal("low rate increased or capped")
	}
}
