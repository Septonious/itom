package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// This fixture models availability for NEW commands. It never advances
// completion times, delays existing receipts, or retries admitted work.
// The 12 ms gap is a deliberately optimistic sensitivity point. The two
// outage lengths are illustrative, not inferred from provider behavior.
type availability struct {
	spacing, outage   time.Duration
	shared, alternate bool
	next              [2][paths]time.Duration
}

func (a *availability) available(d estimate.Direction, preferred int, at time.Duration) (int, bool) {
	n := 1
	if a.alternate {
		n = paths
	}
	for offset := 0; offset < n; offset++ {
		p := (preferred + offset) % paths
		if at < a.next[d][p] {
			continue
		}
		// Pause admission at 10, 30 and 50 s. For an isolated outage,
		// rotate the affected writer and offset it between directions.
		window := at / (20 * time.Second)
		delta := at%(20*time.Second) - 10*time.Second
		if delta >= 0 && delta < a.outage && (a.shared || p == (int(window)+int(d))%paths) {
			continue
		}
		return p, true
	}
	return 0, false
}

func (a *availability) start(cfg conductor.Config) (*conductor.Flight, error) {
	return conductor.NewResponsiveFlight(1, 0, cfg)
}

func (a *availability) step(*testing.T, *conductor.Flight, time.Duration) {}

func (a *availability) begin(f *conductor.Flight, d estimate.Direction, preferred int, n uint64, at time.Duration) (conductor.Ticket, time.Duration, error) {
	path, ok := a.available(d, preferred, at)
	if !ok {
		return conductor.Ticket{}, 0, conductor.ErrBusy
	}
	ticket, retry, err := f.BeginPaced(1, d, path, n, at)
	if err == nil {
		a.next[d][path] = at + a.spacing
	}
	return ticket, retry, err
}

func TestWriterOccupancy(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40 * ms, 45 * ms} {
			for _, timing := range []struct{ period, first time.Duration }{
				{27, 0}, {21, 0}, {20, 0}, {19, 0}, {20, 19}, {20, 21},
			} {
				for _, aligned := range []bool{false, true} {
					trial := writeTrial{grid, timing.period * ms, store, aligned, block, timing.first * ms}
					for _, profile := range []struct {
						name              string
						outage            time.Duration
						shared, alternate bool
					}{
						{"original", 0, false, false},
						{"steady", 0, false, false},
						{"choose0", 0, false, true},
						{"single73", 73 * ms, false, false},
						{"choose73", 73 * ms, false, true},
						{"common73", 73 * ms, true, false},
						{"commonChoose73", 73 * ms, true, true},
						{"single107", 107 * ms, false, false},
						{"choose107", 107 * ms, false, true},
						{"common107", 107 * ms, true, false},
						{"commonChoose107", 107 * ms, true, true},
					} {
						name := fmt.Sprintf("%v/store%d/period%d/first%d/aligned=%t/%s", grid, store/ms, timing.period, timing.first, aligned, profile.name)
						t.Run(name, func(t *testing.T) {
							a := &availability{spacing: 12 * ms, outage: profile.outage, shared: profile.shared, alternate: profile.alternate}
							if profile.name == "original" {
								a.spacing = 0
							}
							trial.replay(t, a)
						})
					}
				}
			}
		}
	}
}
