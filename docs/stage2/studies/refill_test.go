package conductor_test

import (
	"fmt"
	"testing"
	"time"
)

// Additional schedules only. Preserve the primary writer replay.
func TestRefillHoldout(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms / 2, ms} {
		for _, delay := range []time.Duration{41, 44} {
			for _, timing := range [][2]time.Duration{{19, 0}, {22, 0}, {20, 18}, {20, 22}} {
				for _, aligned := range []bool{false, true} {
					w := writeTrial{grid, timing[0] * ms, delay * ms, aligned, block, timing[1] * ms}
					for _, p := range []struct {
						pause  time.Duration
						shared bool
					}{{0, false}, {89, false}, {42, true}} {
						name := fmt.Sprintf("%d/%d/%d/%d/%t/%d/%t", grid/time.Microsecond, delay, timing[0], timing[1], aligned, p.pause, p.shared)
						t.Run(name, func(t *testing.T) {
							r := &writerReplay{spacing: 17 * ms, outage: p.pause * ms, shared: p.shared}
							w.replay(t, r)
							if r.release != ([2][paths]time.Duration{}) {
								t.Fatal("writer still occupied")
							}
						})
					}
				}
			}
		}
	}
}
