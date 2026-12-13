package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

// The owner loop and flights are real. Joins have zero extra cost after
// both directions settle. A fixed artificial delay represents setting up
// and verifying the next owner. No I/O, extra grants or retries.
type drainTrial struct {
	writerReplay
	flight                  *conductor.Flight
	profile                 *conductor.Profile
	handles                 [paths]conductor.AccountOwner
	last                    [paths]time.Duration
	count                   [paths]int
	oldest                  bool
	path                    int
	started, setup, restore time.Duration
	waits                   []time.Duration
	// A denied turn is counted separately from both requests and completed work.
	allow    func(time.Duration) bool
	deferred int
	turn     func(int) int
}

func (r *drainTrial) reserve(f *conductor.Flight, p int, at time.Duration) error {
	h, err := r.profile.Reserve(r.profile.Revision(), 0, p)
	if err != nil {
		return err
	}
	r.handles[p] = h
	for d := range r.owners {
		w, err := f.BindAccountWriter(h, estimate.Direction(d), at)
		if err != nil {
			return err
		}
		r.owners[d][p] = w
	}
	return nil
}

func (r *drainTrial) activate(p int, at time.Duration) error {
	if err := r.profile.Verified(r.handles[p]); err != nil {
		return err
	}
	for d := range r.owners {
		if err := r.owners[d][p].SetReady(true, at); err != nil {
			return err
		}
	}
	return nil
}

func (r *drainTrial) start(cfg conductor.Config) (*conductor.Flight, error) {
	budget := conductor.ProfileBudget{Count: paths, Sockets: paths * 4}
	for i := range paths {
		budget.PerAccount[i] = 4
	}
	p, err := conductor.NewProfile(budget)
	if err != nil {
		return nil, err
	}
	r.profile = p
	demand := conductor.ProfileDemand{{Generation: 1, Target: paths, Allowed: (1 << paths) - 1}}
	if err = p.Reconcile(p.Revision(), demand, conductor.Assignments{}); err != nil {
		return nil, err
	}
	f, err := p.Attach(p.Revision(), 0, 0, cfg)
	if err != nil {
		return nil, err
	}
	for i := range paths {
		if err = r.reserve(f, i, 0); err != nil {
			return nil, err
		}
		if err = r.activate(i, 0); err != nil {
			return nil, err
		}
	}
	r.flight = f
	return f, nil
}

func (r *drainTrial) begin(f *conductor.Flight, d estimate.Direction, preferred int, n uint64, at time.Duration) (conductor.Ticket, time.Duration, error) {
	k, next, err := r.writerReplay.begin(f, d, preferred, n, at)
	if err == nil {
		if k.Path() == r.path {
			return k, 0, fmt.Errorf("admission while draining %d", r.path)
		}
		r.last[k.Path()] = at
	}
	return k, next, err
}

// One interruption per second, eight per cycle, in both directions.
// The alternative order uses only the last local admission on each path.
func (r *drainTrial) step(t *testing.T, f *conductor.Flight, now time.Duration) {
	r.writerReplay.step(t, f, now)
	if r.setup == 0 {
		return
	}
	p := r.profile
	if r.path >= 0 && r.restore == 0 && p.DrainReady(r.handles[r.path]) {
		i := r.path
		h := r.handles[i]
		if r.release[0][i] != 0 || r.release[1][i] != 0 || p.Joined(h) != nil ||
			p.Snapshot().Sockets != 28 || r.reserve(f, i, now) != nil || p.Snapshot().Sockets != 32 ||
			p.Verified(h) != conductor.ErrRevision || p.Failed(h) != conductor.ErrRevision {
			t.Fatal("unsettled or stale owner")
		}
		r.waits = append(r.waits, now-r.started)
		r.restore = now + r.setup
	}
	if r.restore != 0 && r.restore == now {
		if err := r.activate(r.path, now); err != nil {
			t.Fatal(err)
		}
		r.restore, r.path = 0, -1
	}
	const cycle = 20 * time.Second
	second := int(now%cycle/time.Second) - 10
	if now%time.Second != 0 || second < 0 || now >= load {
		return
	}
	if r.turn != nil {
		second = r.turn(second)
	}
	if second < 0 || second >= paths {
		return
	}
	if r.path >= 0 {
		t.Fatal("maintenance overlap")
	}
	round := int(now / cycle)
	i := (second + round) % paths
	if r.oldest {
		i = -1
		for j := range paths {
			k := (j + round) % paths
			if r.count[k] == round && (i < 0 || r.last[k] < r.last[i]) {
				i = k
			}
		}
	}
	if i < 0 || r.count[i] != round {
		t.Fatal("wrong path", i)
	}
	r.count[i]++
	if r.allow != nil && !r.allow(now) {
		r.deferred++
		return
	}
	if p.BeginMaintenance(p.Revision(), r.handles[i]) != nil {
		t.Fatal("missing drain", i)
	}
	r.started, r.path = now, i
	v := p.Snapshot()
	if v.Sockets != 32 || v.Usable[0].Count() != 7 || v.Draining[0] != 1<<i || v.Failed[0] != 0 {
		t.Fatal("wrong occupancy")
	}
}

func (r *drainTrial) finish(t *testing.T) {
	p := r.profile
	if r.path != -1 || r.release != ([2][paths]time.Duration{}) || p.Snapshot().Sockets != 32 ||
		p.Snapshot().Usable[0].Count() != paths || p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}) != nil {
		t.Fatal("incomplete recovery")
	}
	repeats := 0
	if r.setup > 0 {
		repeats = 3
	}
	for i, h := range r.handles {
		if r.count[i] != repeats || !p.DrainReady(h) || p.Joined(h) != nil {
			t.Fatal("incomplete join", i)
		}
	}
	if p.Snapshot().Sockets != 0 || len(r.waits)+r.deferred != repeats*paths || p.Detach(p.Revision(), r.flight) != nil {
		t.Fatal("teardown")
	}
	t.Logf("DRAINS count=%d waits=%v", len(r.waits), r.waits)
}

func TestAccountMaintenance(t *testing.T) {
	const ms = time.Millisecond
	for _, grid := range []time.Duration{ms, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40, 45} {
			for _, period := range []time.Duration{19, 20, 21, 27} {
				for _, aligned := range []bool{false, true} {
					gaps := []time.Duration{12}
					if period == 20 && store == 40 {
						gaps = append(gaps, 18, 20)
					}
					for _, gap := range gaps {
						for _, plan := range []struct {
							setup  time.Duration
							oldest bool
						}{{0, false}, {107, false}, {107, true}, {500, false}, {500, true}} {
							name := fmt.Sprintf("%d/%d/%d/%t/%d/%d/%t", grid/time.Microsecond, store, period, aligned, gap, plan.setup, plan.oldest)
							t.Run(name, func(t *testing.T) {
								trial := writeTrial{grid, period * ms, store * ms, aligned, block, 0}
								r := &drainTrial{setup: plan.setup * ms, oldest: plan.oldest, path: -1}
								r.spacing = gap * ms
								trial.replay(t, r)
								r.finish(t)
							})
						}
					}
				}
			}
		}
	}
}
