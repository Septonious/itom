package conductor_test

import (
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

type point struct {
	due    time.Duration
	ticket conductor.Ticket
	lost   bool
}
type result struct {
	rtt                   q.Distribution
	attempted, lost, late int
	bytes, tail           uint64
	cuts, raises          int
}

type policy string

const (
	fixedDepth  policy = "fixed"
	budgetOnly  policy = "budget"
	pacedBudget policy = "paced"
)

// stress runs a saturated, single-direction slice of the campaign. A bulk
// operation and a periodic small request share the exact same FIFO. Feedback
// includes symmetric propagation, a peer RTT and one completion delay. The
// reverse direction is uncongested. There is no TCP, retry or IMAP model.
// Probes are fixture-only, never an input to Flight. Byte credit is recorded
// at completion, and never for dropped units or during the drain.
func stress(t *testing.T, c q.Campaign, w q.Workload, dir q.Direction, mode policy, depth int) result {
	t.Helper()
	s := c.Scenario
	link, err := q.NewVirtualLink(s)
	if err != nil {
		t.Fatal(err)
	}
	cfg := conductor.Config{Accounts: s.Accounts, Unit: w.UnitBytes, Ceiling: w.UnitBytes * uint64(s.Accounts*depth), Target: 200 * time.Millisecond}
	f, err := conductor.NewFlight(1, w.At, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var res result
	adaptive := mode != fixedDepth
	var retry time.Duration

	var samples []time.Duration
	var observations []int64
	var pending []point
	var phase, peer, path int
	const step = time.Millisecond
	for now := w.At; now < w.Until; now += step {
		for phase+1 < len(s.Phases) && s.Phases[phase+1].At <= now {
			phase++
		}
		for peer+1 < len(c.PeerPhases) && c.PeerPhases[peer+1].At <= now {
			peer++
		}
		// Give each millisecond its own ID range. Matched probes get the same
		// deterministic loss draw regardless of previous bulk throughput.
		id := uint64(now/step) * 1024
		submit := func(n uint64) point {
			id++
			v, e := link.Submit(id, now, dir, n)
			if e != nil || v.Incomplete {
				t.Fatalf("fixture truncated at %v: %+v %v", now, v, e)
			}
			p := s.Phases[phase]
			due := v.Arrival + p.RawRTT/2 + p.StoreDelay + c.PeerPhases[peer].RawRTT
			if v.Dropped {
				due = max(due, now+3*time.Second)
			}
			return point{due: due, lost: v.Dropped}
		}
		remaining := pending[:0]
		for _, p := range pending {
			if p.due > now {
				remaining = append(remaining, p)
				continue
			}
			outcome := estimate.Measured
			if p.lost {
				outcome = estimate.Timeout
			} else {
				res.bytes += w.UnitBytes
				if now >= w.Until-5*time.Second {
					res.tail += w.UnitBytes
				}
			}
			if adaptive {
				if e := f.Finish(p.ticket, now, outcome); e != nil {
					t.Fatal(e)
				}
			}
		}
		pending = remaining
		if (now-w.At)%conductor.MinTick == 0 {
			if now > w.At && adaptive {
				plan, e := f.Tick(1, now)
				if e != nil {
					t.Fatal(e)
				}
				switch plan.Directions[dir].Reason {
				case conductor.Protect:
					res.cuts++
				case conductor.Recover:
					res.raises++
				}
			}
			// Observe at a fixed cadence, including the final request. Record a
			// delayed response even when it finishes after the offer window.
			p := submit(64)
			res.attempted++
			if p.lost {
				observations = append(observations, -1)
				res.lost++
			} else {
				if p.due-now > 750*time.Millisecond {
					res.late++
				}
				samples = append(samples, p.due-now)
				observations = append(observations, int64(p.due-now))
			}
		}
		for now >= retry && len(pending) < s.Accounts*depth {
			var ticket conductor.Ticket
			if adaptive {
				if mode == pacedBudget {
					ticket, retry, err = f.BeginPaced(1, estimate.Direction(dir), path, w.UnitBytes, now)
				} else {
					ticket, err = f.Begin(1, estimate.Direction(dir), path, w.UnitBytes, now)
				}
				if err == conductor.ErrBusy {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			p := submit(w.UnitBytes)
			p.ticket = ticket
			pending = append(pending, p)
			path = (path + 1) % s.Accounts
		}
	}
	res.rtt, err = q.RTT(samples)
	if err != nil || res.attempted != res.rtt.Count+res.lost || res.attempted != int((w.Until-w.At)/conductor.MinTick) {
		t.Fatal(res, err)
	}
	t.Logf("PROBE_NS %s seed=%d dir=%d policy=%s values=%v", s.Name, s.Seed, dir, mode, observations)
	t.Logf("STRESS %s seed=%d dir=%d policy=%s attempts=%d success=%d lost=%d late=%d min=%v median=%v p95=%v p99=%v max=%v Mbps=%.3f last5=%.3f cuts=%d raises=%d", s.Name, s.Seed, dir, mode, res.attempted, res.rtt.Count, res.lost, res.late, res.rtt.Min, res.rtt.Median, res.rtt.P95, res.rtt.P99, res.rtt.Max, float64(res.bytes)*8/(w.Until-w.At).Seconds()/1e6, float64(res.tail)*8/5e6, res.cuts, res.raises)
	return res
}
func TestLosslessStepResponse(t *testing.T) {
	c, err := q.VariableCellularCampaign("plus", 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Scenario.Name = "cellular-lossless"
	for i := range c.Scenario.Phases {
		c.Scenario.Phases[i].LossPPM = 0
	}
	for _, d := range []q.Direction{q.Up, q.Down} {
		fixed := stress(t, c, c.Workloads[2], d, fixedDepth, 4)
		adaptive := stress(t, c, c.Workloads[2], d, budgetOnly, 4)
		if fixed.lost+adaptive.lost != 0 || adaptive.late >= fixed.late || adaptive.rtt.P95 >= fixed.rtt.P95 || adaptive.bytes*10 < fixed.bytes*7 {
			t.Errorf("lossless regression, direction %d", d)
		}
	}
}

func TestCellularStepResponse(t *testing.T) {
	// First 192 seeds are paired with the original controller results.
	// The next 192 exercise the same service changes with different loss draws.
	last := int64(384)
	if testing.Short() {
		last = 3
	}
	for seed := int64(1); seed <= last; seed++ {
		c, err := q.VariableCellularCampaign("plus", seed)
		if err != nil {
			t.Fatal(err)
		}
		w := c.Workloads[2]
		for _, d := range []q.Direction{q.Up, q.Down} {
			fixed := stress(t, c, w, d, fixedDepth, 4)
			for _, mode := range []policy{budgetOnly, pacedBudget} {
				adaptive := stress(t, c, w, d, mode, 4)
				// The loss probability is selected at serialization, so a queue
				// crossing a phase boundary can change the loss outcome despite
				// identical draws. Count every loss against the response deadline.
				if (adaptive.lost+adaptive.late)*2 >= fixed.lost+fixed.late || adaptive.cuts == 0 || adaptive.raises == 0 || adaptive.rtt.P95*2 >= fixed.rtt.P95 || adaptive.bytes*10 < fixed.bytes*7 {
					t.Errorf("cellular regression, seed %d dir %d mode %s", seed, d, mode)
				}
			}
		}
	}
}

func TestHomeStepResponse(t *testing.T) {
	c, e := q.HomeCampaign("plus", 1, 15*time.Second, 40*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	for _, w := range c.Workloads {
		if w.Kind != "bulk" || w.Up.Saturated == w.Down.Saturated {
			continue
		}
		dir := q.Up
		if w.Down.Saturated {
			dir = q.Down
		}
		fixed := stress(t, c, w, dir, fixedDepth, 8)
		active := stress(t, c, w, dir, budgetOnly, 8)
		if fixed != active || active.cuts != 0 || active.rtt.Max > 200*time.Millisecond || active.bytes < 150_000_000*15/8 {
			t.Error("home fixture regressed")
		}
	}
}
