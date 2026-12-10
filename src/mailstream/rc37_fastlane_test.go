package mailstream

import (
	"testing"
	"time"
)

// Baseline rules hold regardless of the opt-in flag; the quiet-gap promotion is
// exactly gated by itom_rc37_fastlane. Bulk framing trailers (no quiet gap) are
// never promoted, so the independent interactive lane is not refilled with bulk.
func TestStreamWritePriorityFastlaneGating(t *testing.T) {
	const bulkRecent = 50 * time.Millisecond // inside the 250ms bulk window
	const bulkOld = 400 * time.Millisecond   // outside it
	const quiet = 40 * time.Millisecond      // > streamBurstQuiet (32ms)
	const busy = 5 * time.Millisecond        // part of an active burst

	// Oversized or burst-accumulated writes are never interactive.
	if streamWritePriority(4097, 0, quiet, bulkOld) {
		t.Fatal("oversized write must not take the interactive lane")
	}
	if streamWritePriority(1000, 4000, quiet, bulkOld) {
		t.Fatal("a write completing a >4KiB burst must not be interactive")
	}
	// A small isolated write well clear of bulk is always interactive.
	if !streamWritePriority(512, 0, quiet, bulkOld) {
		t.Fatal("small isolated write clear of bulk must be interactive")
	}
	// A bulk framing trailer (small, no quiet gap, just after bulk) is never
	// promoted, flag on or off.
	if streamWritePriority(512, 0, busy, bulkRecent) {
		t.Fatal("bulk framing trailer must never be promoted")
	}
	// The gated case: small write, quiet gap, but still inside the bulk window.
	got := streamWritePriority(512, 0, quiet, bulkRecent)
	if got != rc37FastlaneEnabled {
		t.Fatalf("quiet-gap promotion = %v, want %v (itom_rc37_fastlane)", got, rc37FastlaneEnabled)
	}
}
