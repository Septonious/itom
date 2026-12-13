package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// Unlike the reference study, this fixture only supplies readiness and
// command completions. The flight owner makes the actual path decision.
type writerReplay struct {
	spacing, outage time.Duration
	shared          bool
	owners          [2][paths]*conductor.Writer
	commands        [2][paths]conductor.Ticket
	release         [2][paths]time.Duration
}

func (r *writerReplay) start(cfg conductor.Config) (*conductor.Flight, error) {
	f, err := conductor.NewWriterFlight(1, 0, cfg)
	if err != nil {
		return nil, err
	}
	for d := estimate.Upload; d <= estimate.Download; d++ {
		for p := range paths {
			w, err := f.BindWriter(1, d, p, 0)
			if err != nil {
				return nil, err
			}
			if err = w.SetReady(true, 0); err != nil {
				return nil, err
			}
			r.owners[d][p] = w
		}
	}
	return f, nil
}

func (r *writerReplay) step(t *testing.T, f *conductor.Flight, now time.Duration) {
	delta := now%(20*time.Second) - 10*time.Second
	for d := estimate.Upload; d <= estimate.Download; d++ {
		for p := range paths {
			if due := r.release[d][p]; due != 0 && due <= now {
				if err := f.WriterDone(r.commands[d][p], true, now); err != nil {
					t.Fatal(err)
				}
				r.release[d][p] = 0
			}
			if r.outage != 0 && (delta == 0 || delta == r.outage) && (r.shared || p == (int(now/(20*time.Second))+int(d))%paths) {
				if err := r.owners[d][p].SetReady(delta != 0, now); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func (r *writerReplay) begin(f *conductor.Flight, d estimate.Direction, preferred int, n uint64, at time.Duration) (conductor.Ticket, time.Duration, error) {
	k, retry, err := f.BeginAvailable(1, d, preferred, n, at)
	if err == nil {
		p := k.Path()
		if r.release[d][p] != 0 {
			return k, 0, fmt.Errorf("writer %d double booked", p)
		}
		r.release[d][p] = at + r.spacing
		r.commands[d][p] = k
	}
	return k, retry, err
}

func TestWriterFlightReplay(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40 * ms, 45 * ms} {
			for _, timing := range []struct{ period, first time.Duration }{
				{27, 0}, {21, 0}, {20, 0}, {19, 0}, {20, 19}, {20, 21},
			} {
				for _, aligned := range []bool{false, true} {
					trial := writeTrial{grid, timing.period * ms, store, aligned, block, timing.first * ms}
					gaps := []time.Duration{12 * ms}
					if store == 40*ms && timing.period == 20 && timing.first == 0 {
						gaps = append(gaps, 16*ms, 18*ms, 19*ms, 20*ms)
					}
					for _, gap := range gaps {
						for _, profile := range []struct {
							name   string
							outage time.Duration
							shared bool
						}{
							{"choose0", 0, false},
							{"choose73", 73 * ms, false},
							{"commonChoose73", 73 * ms, true},
							{"choose107", 107 * ms, false},
							{"commonChoose107", 107 * ms, true},
						} {
							if gap != 12*ms && profile.outage == 73*ms {
								continue
							}
							name := fmt.Sprintf("%v/store%d/period%d/first%d/aligned=%t/gap%d/%s", grid, store/ms, timing.period, timing.first, aligned, gap/ms, profile.name)
							t.Run(name, func(t *testing.T) {
								r := &writerReplay{spacing: gap, outage: profile.outage, shared: profile.shared}
								trial.replay(t, r)
								if r.release != ([2][paths]time.Duration{}) {
									t.Fatal("writer still occupied after drain")
								}
							})
						}
					}
				}
			}
		}
	}
}
