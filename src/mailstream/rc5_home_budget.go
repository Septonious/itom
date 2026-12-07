package mailstream

import "time"

// Diagnostic arm only. The previous home duplex screen showed >170 Mbps UL
// but ~11 MiB actual flight and >250 ms pinned P95. Limit measured fast-path
// publication to approximately 128 Mbps of carrier bytes, and retain enough
// flight for the measured full DATA round plus 100 ms. No promise of useful
// throughput follows from carrier bytes; only sink verification can establish it.
const rc5HomePacingCeiling = 16_000_000.0
const rc9HomeQualificationRate = 12_500_000.0

func (w *deliveryWindow) homeBudgetActive() bool {
	return w.adaptive && w.saturatedBase > 0 && w.saturatedBase <= 300*time.Millisecond && (w.rate >= rc9HomeQualificationRate || w.pacer.homeQualified)
}

func (w *deliveryWindow) homeFlightCeiling() int {
	if !w.homeBudgetActive() {
		return 0
	}
	// A transiently low sample must not reopen the full generic window.
	// Retain the qualification-rate BDP floor, not the previous large grant;
	// the actual pacing rate still follows current delivery evidence.
	rate := min(max(w.rate, rc9HomeQualificationRate), rc5HomePacingCeiling)
	horizon := max(w.base, w.saturatedBase) + 100*time.Millisecond
	return max(initialDeliveryWindow, int(rate*horizon.Seconds()))
}

func (w *deliveryWindow) homePacingCeiling(rate float64) float64 {
	if !w.homeBudgetActive() {
		return rate
	}
	return min(rate, rc5HomePacingCeiling)
}
