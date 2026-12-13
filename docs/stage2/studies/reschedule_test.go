package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// Change only how long each newly admitted command actually remains
// occupied. Neither the admission policy nor the restart queue gets a
// forecast. All policies receive the same sequence of service windows.
type rescheduleTrial struct {
	spareTrial
	after, until    time.Duration
	affected        int
	maxHold, issued int
	blind           bool
	actions         []byte
}

func (r *rescheduleTrial) start(cfg conductor.Config) (*conductor.Flight, error) {
	r.turn = r.nextTurn
	return r.drainTrial.start(cfg)
}

func (r *rescheduleTrial) begin(f *conductor.Flight, d estimate.Direction, path int, n uint64, at time.Duration) (conductor.Ticket, time.Duration, error) {
	phase := at % (20 * time.Second)
	r.spacing = 12 * time.Millisecond
	if phase >= r.after && phase < r.until && (r.affected == 2 || int(d) == r.affected) {
		r.spacing = 20 * time.Millisecond
	}
	return r.drainTrial.begin(f, d, path, n, at)
}

// Exactly eight requests per cycle, one due per second starting at 10.
// Catch up only at the ordinary cadence. Never replace two at once.
// A rejected opportunity is not a completed request.
func (r *rescheduleTrial) nextTurn(index int) int {
	if index == 0 {
		r.issued = 0
	}
	if r.issued == paths {
		r.actions = append(r.actions, '-')
		return -1
	}
	busy := max(r.occupation[0], r.occupation[1]) >= (paths-1)*time.Second
	if (busy || r.blind) && index-r.issued < r.maxHold {
		r.actions = append(r.actions, 'W')
		return -1
	}
	action := byte('Y')
	if busy {
		action = 'B'
	}
	r.actions = append(r.actions, action)
	r.issued++
	return r.issued - 1
}

func TestRescheduleBoundary(t *testing.T) {
	blind := &rescheduleTrial{maxHold: 2, blind: true}
	for i := range 10 {
		if blind.nextTurn(i) != max(-1, i-2) {
			t.Fatal("wrong time control")
		}
	}
	for _, dir := range []int{0, 1} {
		r := &rescheduleTrial{maxHold: 2}
		if r.nextTurn(0) != 0 {
			t.Fatal("clear")
		}
		r.occupation[dir] = 7 * time.Second
		if r.nextTurn(1) != -1 || r.nextTurn(2) != -1 || r.nextTurn(3) != 1 {
			t.Fatal("deadline")
		}
		r.occupation[dir]--
		for i := 4; i < 10; i++ {
			if r.nextTurn(i) != i-2 {
				t.Fatal("lost work")
			}
		}
		if r.nextTurn(0) != 0 || string(r.actions) != "YWWBYYYYYYY" {
			t.Fatal("reset", string(r.actions))
		}
	}
}

func TestReschedule(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40, 45} {
			for _, aligned := range []bool{false, true} {
				for _, phase := range [][2]int{{0, 0}, {8, 12}, {13, 17}, {8, 20}, {17, 20}} {
					for _, affected := range []int{0, 1, 2} {
						if phase[0] == 0 && affected != 2 {
							continue
						}
						for _, policy := range []string{"fixed", "passive", "blind"} {
							name := fmt.Sprintf("%d/%d/%t/%d/%d/%d/%s", grid/time.Microsecond, store, aligned, phase[0], phase[1], affected, policy)
							t.Run(name, func(t *testing.T) {
								r := &rescheduleTrial{blind: policy == "blind", affected: affected, after: time.Duration(phase[0]) * time.Second, until: time.Duration(phase[1]) * time.Second}
								if policy != "fixed" {
									r.maxHold = 2
								}
								r.setup, r.path = 500*ms, -1
								trial := writeTrial{grid, 20 * ms, store * ms, aligned, block, 0}
								trial.replay(t, r)
								r.finish(t)
								if len(r.actions) != 30 || len(r.waits) != 24 || r.deferred != 0 {
									t.Fatal("unfinished requests")
								}
								t.Logf("TURNS choices=%s", r.actions)
							})
						}
					}
				}
			}
		}
	}
}
