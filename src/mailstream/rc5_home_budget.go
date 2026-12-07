package mailstream

import "time"

// Conservative starting budget. The previous home duplex screen showed >170 Mbps UL
// but ~11 MiB actual flight and >250 ms pinned P95. Limit measured fast-path
// publication to approximately 128 Mbps of carrier bytes, and retain enough
// flight for the measured full DATA round plus 100 ms. No promise of useful
// throughput follows from carrier bytes; only sink verification can establish it.
// RC19 can lift this starting cap only through independently corroborated feedback.
const rc5HomePacingCeiling = 16_000_000.0

func (w *deliveryWindow) homeBudgetActive() bool {
	return w.adaptive && w.saturatedBase > 0 && w.saturatedBase <= 300*time.Millisecond && w.rate > 0 && (w.rate >= 12_500_000 || w.homeProbe.ceiling > 0)
}

func (w *deliveryWindow) homeFlightCeiling() int {
	if !w.homeBudgetActive() {
		return 0
	}
	rate := min(w.rate, w.homeRateCeiling())
	horizon := max(w.base, w.saturatedBase) + 100*time.Millisecond
	return max(initialDeliveryWindow, int(rate*horizon.Seconds()))
}

func (w *deliveryWindow) homePacingCeiling(rate float64) float64 {
	if !w.homeBudgetActive() {
		return rate
	}
	return min(rate, w.homeRateCeiling())
}
