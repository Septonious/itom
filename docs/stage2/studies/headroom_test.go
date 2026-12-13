package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
)

// Passive counters only. The replay samples already open commands on
// the simulation grid before processing their completions. Neither the
// planned spacing nor future service time enters the decision.
type spareTrial struct {
	drainTrial
	policy     string
	lastStep   time.Duration
	occupation [2]time.Duration
	ceiling    uint64
	choices    []byte
}

func (r *spareTrial) start(cfg conductor.Config) (*conductor.Flight, error) {
	f, err := r.drainTrial.start(cfg)
	if err != nil {
		return nil, err
	}
	r.ceiling = cfg.Ceiling
	r.allow = r.decide
	return f, f.TraceDecisions(true)
}

func (r *spareTrial) step(t *testing.T, f *conductor.Flight, at time.Duration) {
	delta := at - r.lastStep
	for d := range r.release {
		for _, due := range r.release[d] {
			if due != 0 {
				r.occupation[d] += delta
			}
		}
	}
	r.lastStep = at
	r.drainTrial.step(t, f, at)
	if at%time.Second == 0 {
		r.occupation = [2]time.Duration{}
	}
}

// The scheduler samples before the tick on this grid. Its newest complete
// decision interval must end exactly one tick ago. Missing pressure
// evidence cannot authorize a voluntary interruption.
func (r *spareTrial) decide(at time.Duration) bool {
	code := byte('Y')
	if r.policy != "fixed" {
		for _, busy := range r.occupation {
			if busy >= (paths-1)*time.Second {
				code = 'W'
			}
		}
	}
	if r.policy == "both" && code == 'Y' {
		var recent [4]conductor.TickSummary
		n, _ := r.flight.RecentDecisions(recent[:])
		if n != len(recent) || !spareCredit(at, r.ceiling, recent) {
			code = 'C'
		}
	}
	r.choices = append(r.choices, code)
	return code == 'Y'
}

func spareCredit(now time.Duration, ceiling uint64, history [4]conductor.TickSummary) bool {
	var used [2]uint64
	for i, h := range history {
		if h.At != now-time.Duration(len(history)-i)*conductor.MinTick || h.Span != conductor.MinTick {
			return false
		}
		for d, x := range h.Directions {
			if x.Verified == 0 || x.Late != 0 || x.Ambiguous != 0 || x.Timeouts != 0 || x.Overdue != 0 || x.Limit != ceiling || x.InFlight > ceiling {
				return false
			}
			used[d] += x.InFlight
		}
	}
	for _, total := range used {
		if total*paths >= ceiling*(paths-1)*uint64(len(history)) {
			return false
		}
	}
	return true
}

func TestSpareCredit(t *testing.T) {
	const ceiling = 4 << 20
	var history [4]conductor.TickSummary
	for i := range history {
		h := &history[i]
		h.Span, h.At = conductor.MinTick, time.Duration(i+1)*conductor.MinTick
		for d := range h.Directions {
			h.Directions[d].Limit = ceiling
			h.Directions[d].Verified = 1
			h.Directions[d].InFlight = ceiling * 7 / 8
		}
	}
	at := 5 * conductor.MinTick
	if spareCredit(at, ceiling, history) {
		t.Fatal("exact boundary")
	}
	history[0].Directions[0].InFlight--
	if spareCredit(at, ceiling, history) {
		t.Fatal("missing reverse pressure")
	}
	history[0].Directions[1].InFlight--
	if !spareCredit(at, ceiling, history) || spareCredit(at+1, ceiling, history) {
		t.Fatal("threshold or freshness")
	}
	history[2].Directions[1].Verified = 0
	if spareCredit(at, ceiling, history) {
		t.Fatal("missing progress")
	}
	history[2].Directions[1].Verified = 1
	history[1].Directions[0].Ambiguous++
	if spareCredit(at, ceiling, history) {
		t.Fatal("uncertainty")
	}
}

func TestPassiveHeadroom(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40, 45} {
			for _, timing := range [][2]time.Duration{{19, 0}, {20, 0}, {21, 0}, {27, 0}, {20, 19}, {20, 21}} {
				period, first := timing[0], timing[1]
				gaps := []time.Duration{12}
				if store == 40 && period == 20 && first == 0 {
					gaps = append(gaps, 16, 18, 19, 20)
				}
				for _, gap := range gaps {
					for _, aligned := range []bool{false, true} {
						for _, policy := range []string{"fixed", "writers", "both"} {
							name := fmt.Sprintf("%d/%d/%d/%d/%d/%t/%s", grid/time.Microsecond, store, period, first, gap, aligned, policy)
							t.Run(name, func(t *testing.T) {
								r := &spareTrial{policy: policy}
								r.spacing, r.setup, r.path = gap*ms, 500*ms, -1
								trial := writeTrial{grid, period * ms, store * ms, aligned, block, first * ms}
								trial.replay(t, r)
								r.finish(t)
								if len(r.choices) != 24 {
									t.Fatal("incomplete decisions")
								}
								t.Logf("TURNS choices=%s deferred=%d", r.choices, r.deferred)
							})
						}
					}
				}
			}
		}
	}
}
