package tunnel

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// Overlay on src/core/tunnel. No real network. Exercise a single refusal
// interval at each slot in and immediately before each short phase. Delayed
// re-offer is a control for the experiment only. No sent probe is retried.
type coverageStudy struct{ cases, misses, offers, admitted int }

func (c *coverageStudy) run(t *testing.T, ids []string, begin, end, lag int, busy func(int, string) bool) {
	t.Helper()
	c.cases++
	var actual pinnedSweep
	var seen [8]bool
	var pending [2]string
	accepted := 0
	for tick := 0; tick < end; tick++ {
		calls := 0
		start := func(id string) bool {
			calls++
			if tick >= begin {
				c.offers++
			}
			if busy(tick, id) {
				return false
			}
			accepted++
			if tick >= begin {
				seen[id[0]-'a'] = true
				c.admitted++
			}
			return true
		}
		if lag == 1 {
			actual.offer(ids, start)
		} else {
			id := ids[tick%len(ids)]
			idx := tick % len(pending)
			retry := pending[idx]
			pending[idx] = ""
			if !start(id) && lag == 2 {
				pending[idx] = id
			}
			if retry != "" {
				start(retry)
			}
		}
		if calls > 2 || accepted > tick+1 {
			t.Fatalf("admission bound %d %d", lag, tick)
		}
	}
	if slices.Contains(seen[:], false) {
		c.misses++
	}
}

func TestShortPhaseAdmissionStudy(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	if accountGroupTick != 250*time.Millisecond {
		t.Fatal("change slot counts with cadence")
	}
	for _, width := range []int{12, 14, 15, 16} {
		for _, blocked := range []int{0, 1, 2, 3, 4, 8} {
			var stats [3]coverageStudy
			for phase := 0; phase < 8; phase++ {
				begin := 16 + phase
				end := begin + width
				for refusal := begin - 8; refusal < end; refusal++ {
					for _, busy := range ids {
						for lag := range stats {
							stats[lag].run(t, ids, begin, end, lag, func(tick int, id string) bool {
								return id == busy && tick >= refusal && tick < refusal+blocked
							})
						}
					}
				}
			}
			for lag, c := range stats {
				if blocked == 0 && c.misses != 0 {
					t.Fatal("unblocked coverage gap")
				}
				if width == 12 && blocked == 2 && lag == 1 && c.misses == 0 {
					t.Fatal("failed to reproduce short phase gap")
				}
				fmt.Printf("phase=%d blocked=%d retry=%d cases=%d misses=%d offers=%d admitted=%d\n", width, blocked, lag, c.cases, c.misses, c.offers, c.admitted)
			}
		}
	}
	// Counterexample: a periodic busy interval can line up with a longer retry.
	for lag, want := range []int{1, 0, 1} {
		var c coverageStudy
		c.run(t, ids, 16, 28, lag, func(tick int, id string) bool { return id == "a" && tick%2 == 0 })
		if c.misses != want {
			t.Fatalf("retry lag %d periodic misses %d, want %d", lag, c.misses, want)
		}
	}
}
