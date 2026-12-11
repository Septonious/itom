package core

import "time"

// Owner-local directional wire budgets. They are ceilings, never polling
// targets. Charge DNS message bytes plus a conservative IP/UDP overhead.
//
// These are ITOM's conservative DNS-lane budgets, deliberately below the
// transport's own 15 Mbps per-direction pacer (directionBytesPerSecond): the
// transport keeps its 15 Mbps hard ceiling and may briefly use that headroom,
// while ITOM meters what it offers through DNS to these totals. 500 kbps each
// way is reserved for prioritized internal/feedback packets; the remainder (up
// to the 75% cap in EmbeddedFastDataAllowance) carries real data.
const (
	EmbeddedUploadBPS          = 5000000
	EmbeddedDownloadBPS        = 10000000
	EmbeddedInternalReserveBPS = 500000
	EmbeddedWireOverhead       = 96
	EmbeddedDNSMaxSize         = 512
	EmbeddedMaxResponseCharge  = EmbeddedDNSMaxSize + EmbeddedWireOverhead
	EmbeddedMaxQueryRate       = EmbeddedDownloadBPS / (8 * EmbeddedMaxResponseCharge)
)

func EmbeddedQueryRate(uploadCharge, responseCharge int) int {
	if uploadCharge <= 0 || responseCharge <= 0 {
		return 0
	}
	return min(EmbeddedUploadBPS/(8*uploadCharge), EmbeddedDownloadBPS/(8*responseCharge))
}

// Virtual-time byte bucket, operated under the caller's existing mutex.
// Permits a small byte-bounded arrival burst, without per-packet timers or
// scanning a history. A rejected request must not advance the ledger.
func AdmitEmbeddedWire(now time.Time, next *time.Time, charge, bps int) bool {
	if charge <= 0 || charge > EmbeddedMaxResponseCharge || bps <= 0 {
		return false
	}
	interval := func(n int) time.Duration {
		return time.Duration((int64(n)*8*int64(time.Second) + int64(bps) - 1) / int64(bps))
	}
	base := *next
	if base.Before(now) {
		base = now
	}
	end := base.Add(interval(charge))
	if end.After(now.Add(3 * interval(EmbeddedMaxResponseCharge))) {
		return false
	}
	*next = end
	return true
}

// EmbeddedFastDataAllowance is the future data scheduler's directional policy.
// Rates are charged wire bits/s, not user payload bytes/s. Reserve capacity
// even when control demand is quiet; internal traffic may exceed the reserve.
// A zero estimate admits no application data. The scheduler must revalidate
// queued data and prioritize control on every dispatch; this calculation alone
// is not a guarantee of external resolver capacity. No DATA service is enabled
// by this helper.
func EmbeddedFastDataAllowance(estimatedBPS, currentInternalBPS, meanInternalBPS, hardBPS int64) (reserve, data int64) {
	capacity := max(int64(0), min(estimatedBPS, hardBPS))
	current := max(int64(0), min(currentInternalBPS, capacity))
	mean := max(int64(0), min(meanInternalBPS, capacity))
	reserve = min(capacity, max(int64(EmbeddedInternalReserveBPS), current+mean+16000))
	data = max(int64(0), min(capacity-reserve, capacity*3/4-current))
	return
}
