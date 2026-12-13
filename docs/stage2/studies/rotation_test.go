package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// Compare equal per-writer downtime only when the start of the pause
// is controllable. The shared failure control still pauses all writers.
type rotationReplay struct {
	writerReplay
	offset, pause, stride time.Duration
	width                 int
	down                  [paths]bool
	started, downtime     [paths]time.Duration
	count                 [paths]int
}

func (r *rotationReplay) step(t *testing.T, f *conductor.Flight, now time.Duration) {
	r.writerReplay.step(t, f, now)
	const cycle = 20 * time.Second
	elapsed := now%cycle - r.offset
	if elapsed < 0 || elapsed > r.stride*time.Duration(paths/r.width-1)+r.pause {
		return
	}
	for i := range paths {
		offset := elapsed - time.Duration(i/r.width)*r.stride
		if offset != 0 && offset != r.pause {
			continue
		}
		// A planned role rotation affects both directions on this path.
		path := (i + int(now/cycle)) % paths
		closing := offset == 0
		if r.down[path] == closing {
			t.Fatal("overlapping pause")
		}
		for d := estimate.Upload; d <= estimate.Download; d++ {
			if err := r.owners[d][path].SetReady(!closing, now); err != nil {
				t.Fatal(err)
			}
		}
		if closing {
			r.started[path] = now
			r.count[path]++
		} else {
			r.downtime[path] += now - r.started[path]
		}
		r.down[path] = closing
	}
}

func (r *rotationReplay) begin(f *conductor.Flight, d estimate.Direction, preferred int, n uint64, now time.Duration) (conductor.Ticket, time.Duration, error) {
	k, retry, err := r.writerReplay.begin(f, d, preferred, n, now)
	if err == nil && r.down[k.Path()] {
		return k, 0, fmt.Errorf("occupied path %d granted during pause", k.Path())
	}
	return k, retry, err
}

func (r *rotationReplay) check(t *testing.T) {
	if r.release != ([2][paths]time.Duration{}) {
		t.Fatal("unsettled writer")
	}
	for p := range paths {
		if r.down[p] || r.count[p] != 3 || r.downtime[p] != 3*r.pause {
			t.Fatal("incorrect outage budget", p)
		}
	}
}

type rotationPlan struct {
	width  int
	stride time.Duration
}

func (w writeTrial) compareRotations(t *testing.T, gap, offset, pause time.Duration, plans []rotationPlan) {
	const ms = time.Millisecond
	if offset < 0 || pause <= 0 || offset%w.grid != 0 || pause%w.grid != 0 || gap%w.grid != 0 {
		t.Fatal("invalid pause")
	}
	for _, p := range plans {
		if p.width < 1 || paths%p.width != 0 || p.stride%w.grid != 0 || (p.width < paths && p.stride < pause) ||
			offset+time.Duration(paths/p.width-1)*p.stride+pause >= 20*time.Second {
			t.Fatal("overlapping plans")
		}
		name := fmt.Sprintf("%d/%d/%t/%d/%d/%d/%d/%d/%d", w.grid/time.Microsecond, w.store/ms, w.aligned, w.period/ms, w.firstHalf/ms, gap/ms, pause/ms, p.width, p.stride/ms)
		t.Run(name, func(t *testing.T) {
			r := &rotationReplay{offset: offset, pause: pause, stride: p.stride, width: p.width}
			r.spacing = gap
			w.replay(t, r)
			r.check(t)
		})
	}
}

func TestWriterRotation(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40, 45} {
			for _, timing := range [][2]time.Duration{{27, 0}, {21, 0}, {20, 0}, {19, 0}, {20, 19}, {20, 21}} {
				for _, aligned := range []bool{false, true} {
					trial := writeTrial{grid, timing[0] * ms, store * ms, aligned, block, timing[1] * ms}
					gaps := []time.Duration{12}
					if store == 40 && timing == [2]time.Duration{20, 0} {
						gaps = append(gaps, 16, 18, 19, 20)
					}
					for _, gap := range gaps {
						for _, pause := range []time.Duration{73 * ms, 107 * ms} {
							if gap != 12 && pause == 73*ms {
								continue
							}
							trial.compareRotations(t, gap*ms, 10*time.Second, pause, []rotationPlan{
								{8, 0}, {4, pause}, {2, pause}, {1, pause}, {1, time.Second},
							})
						}
					}
				}
			}
		}
	}
}

// Move the first interruption relative to the phase clock. The last
// alternative also walks through different phases within each cycle.
func TestWriterRotationShift(t *testing.T) {
	const ms = time.Millisecond
	for _, store := range []time.Duration{41, 44} {
		for _, period := range []time.Duration{19, 20, 22} {
			for _, aligned := range []bool{false, true} {
				trial := writeTrial{ms / 2, period * ms, store * ms, aligned, block, 0}
				for _, gap := range []time.Duration{13, 17, 19} {
					for _, pause := range []time.Duration{89 * ms, 133 * ms} {
						trial.compareRotations(t, gap*ms, 5137*ms, pause, []rotationPlan{
							{8, 0}, {1, pause}, {1, time.Second}, {1, 877 * ms},
						})
					}
				}
			}
		}
	}
}
