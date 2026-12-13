package conductor_test

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

// Keep each application's release time independent of admission. Even if
// byte credit runs out, the source continues producing whole 64 KiB writes.
const (
	block = 64 << 10
	load  = 60 * time.Second
	drain = 5 * time.Second
	paths = 8
)

type writeTrial struct {
	grid, period, store time.Duration
	aligned             bool
	unit                int
	firstHalf           time.Duration // optional first 25 releases, paired with 40 ms minus this period
}

func TestHomeWrites(t *testing.T) {
	for _, grid := range []time.Duration{time.Millisecond, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40, 42, 45} {
			for _, ms := range []time.Duration{27, 25, 22, 21, 20, 19} {
				for _, aligned := range []bool{false, true} {
					units := []int{block}
					// Compare fragmentation at identical source times and byte counts.
					if ms == 20 {
						units = append(units, block/2)
					}
					for _, unit := range units {
						trial := writeTrial{grid, ms * time.Millisecond, store * time.Millisecond, aligned, unit, 0}
						t.Run(fmt.Sprintf("%s/store%d/period%d/aligned=%t/unit=%d", grid, store, ms, aligned, unit), trial.run)
					}
				}
			}
		}
	}
}

func (w writeTrial) ready(i int) time.Duration {
	at := time.Duration(i/paths) * w.period
	spacing := w.period
	if w.firstHalf != 0 {
		// Alternate 25 groups at 19 ms and 25 at 21 ms, or the reverse.
		n := i / paths
		rem := n % 50
		first, second := w.firstHalf, 2*w.period-w.firstHalf
		at = time.Duration(n/50)*time.Second + time.Duration(min(rem, 25))*first + time.Duration(max(0, rem-25))*second
		spacing = first
		if rem >= 25 {
			spacing = second
		}
	}
	if !w.aligned {
		at += time.Duration(i%paths) * spacing / paths
	}
	return at
}

func (w writeTrial) run(t *testing.T) { w.replay(t, nil) }

// A study may withhold a writer before a grant. No change to source
// timing, controller credit, observer traffic or outstanding tickets.
type writerWindow interface {
	start(conductor.Config) (*conductor.Flight, error)
	step(*testing.T, *conductor.Flight, time.Duration)
	begin(*conductor.Flight, estimate.Direction, int, uint64, time.Duration) (conductor.Ticket, time.Duration, error)
}

func (w writeTrial) replay(t *testing.T, writers writerWindow) {
	blocks := int(load/w.period) * paths
	grid, unit := w.grid, w.unit
	c, err := q.HomeCampaign("plus", 1, load, w.store)
	if err != nil {
		t.Fatal(err)
	}
	// Reuse only the access schedules. This independent fixed-offer replay
	// has one duplex interval plus a drain.
	c.Workloads = []q.Workload{{Until: load, Kind: "bulk"}}
	b := bidirectional{
		campaign: c, quantum: grid, paced: true,
		stats:    make([][2]segmentStats, 1),
		bySecond: make([][2]uint64, (load+drain)/time.Second),
	}
	for i, phases := range [][]q.LinkPhase{c.Scenario.Phases, c.PeerPhases} {
		s := c.Scenario
		s.Phases = phases
		b.links[i], err = q.NewVirtualLink(s)
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg := conductor.Config{Accounts: paths, Unit: uint64(unit), Ceiling: 4 << 20, Target: homeTarget}
	if writers != nil {
		b.owner, err = writers.start(cfg)
	} else {
		b.owner, err = conductor.NewResponsiveFlight(1, 0, cfg)
	}
	if err != nil {
		t.Fatal(err)
	}
	parts := block / unit
	// Receipts can arrive out of order. Close a source block only after
	// all fragments have been verified and earlier blocks on its path closed.
	var completed [2][]time.Duration
	for d := range completed {
		completed[d] = make([]time.Duration, blocks*parts)
	}
	b.sinks = new([2][]q.Arrival)
	for b.now = 0; b.now < load+drain; b.now += grid {
		if b.phase+1 < len(c.Scenario.Phases) && b.now >= c.Scenario.Phases[b.phase+1].At {
			b.phase++
		}
		for _, e := range b.events {
			if e.due > b.now || e.hop != 4 || e.observer || e.dropped {
				continue
			}
			slot := &completed[e.dir][e.index]
			if *slot != 0 || e.expired {
				t.Fatal("duplicate or expired completion")
			}
			*slot = b.now
		}
		b.advance(t)
		if writers != nil {
			writers.step(t, b.owner, b.now)
		}
		if b.now > 0 && b.now%conductor.MinTick == 0 {
			if _, err = b.owner.Tick(1, b.now); err != nil {
				t.Fatal(err)
			}
		}
		for d := estimate.Upload; d <= estimate.Download; d++ {
			s := &b.stats[0][d]
			if b.now < load {
				// Empty offer runs only the shared, independent observer.
				b.offer(t, 0, d, c.Workloads[0], q.Offer{})
			}
			for b.now >= b.retry[d] && s.attempts < blocks*parts {
				i := s.attempts / parts
				at := w.ready(i)
				if at > b.now {
					break
				}
				path := i % paths
				var ticket conductor.Ticket
				var retry time.Duration
				if writers != nil {
					ticket, retry, err = writers.begin(b.owner, d, path, uint64(unit), b.now)
				} else {
					ticket, retry, err = b.owner.BeginPaced(1, d, path, uint64(unit), b.now)
				}
				b.retry[d] = retry
				if err == conductor.ErrBusy {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				path = ticket.Path()
				e := exchange{ticket: ticket, started: b.now, ready: at, dir: d, path: path, n: uint64(unit), index: s.attempts}
				b.send(t, &e)
				b.events = append(b.events, e)
				b.outstanding[d][path]++
				s.attempts++
				s.offered += e.n
			}
		}
	}
	if len(b.events) != 0 {
		t.Fatal("incomplete drain")
	}
	b.verifyTimeline(t)
	for d, v := range completed {
		if writers != nil {
			var units [paths]int
			for i, series := range b.perPath[d] {
				units[i] = len(series)
				if b.outstanding[d][i] != 0 {
					t.Fatal("unsettled grant")
				}
			}
			t.Logf("verified units dir=%d per_path=%v", d, units)
		}
		w.report(t, d, b.stats[0][d], b.bySecond, v, b.sinks[d])
	}
}

func (w writeTrial) report(t *testing.T, d int, s segmentStats, bySecond [][2]uint64, v []time.Duration, arrivals []q.Arrival) {
	parts := block / w.unit
	blocks := len(v) / parts
	if s.received != uint64(blocks*block) || s.confirmed != s.received || s.offered != s.received ||
		len(s.samples) != int(load/conductor.MinTick) || s.attempts != len(v) || len(s.data) != len(v) || len(s.queued) != len(v) {
		t.Fatal("missing traffic", d)
	}
	writes := make([]time.Duration, 0, blocks)
	var last [paths]time.Duration
	for i := 0; i < blocks; i++ {
		for _, end := range v[i*parts : (i+1)*parts] {
			if end == 0 {
				t.Fatal("missing receipt")
			}
			last[i%paths] = max(last[i%paths], end)
		}
		writes = append(writes, last[i%paths]-w.ready(i))
	}
	worst := uint64(block * blocks)
	for i := 5; i+10 <= int(load/time.Second); i++ {
		var n uint64
		for _, sec := range bySecond[i : i+10] {
			n += sec[d]
		}
		worst = min(worst, n)
	}
	start, exact, err := q.MinimumWindow(5*time.Second, load, 10*time.Second, arrivals)
	if err != nil || exact > worst {
		t.Fatal("invalid sliding window", start, exact, worst, err)
	}
	dist, err := q.RTT(writes)
	if err != nil {
		t.Fatal(err)
	}
	obs, err := q.RTT(s.samples)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := q.RTT(s.data)
	if err != nil {
		t.Fatal(err)
	}
	waits := make([]time.Duration, len(s.data))
	for i, r := range s.data {
		waits[i] = s.queued[i] - r
		if waits[i] < 0 {
			t.Fatal("receipt precedes release")
		}
	}
	sort.Slice(waits, func(i, j int) bool { return waits[i] < waits[j] })
	late := 0
	for _, r := range writes {
		if r > homeTarget {
			late++
		}
	}
	// Wait can be zero. RTT intentionally rejects zeros.
	rank := func(percent int) time.Duration { return waits[(len(waits)*percent+99)/100-1] }
	t.Logf("dir=%d wire=%d worst10=%.3f aligned_bytes=%d window_bytes=%d window_ns=%d attempts=%d lost=0 late=%d writes=%+v observer=%+v service=%+v wait=%v/%v/%v/%v/%v",
		d, w.unit, float64(exact)*8e-7, worst, exact, start.Nanoseconds(), blocks, late, dist, obs, svc, waits[0], rank(50), rank(95), rank(99), rank(100))
	if late != 0 || obs.Max > homeTarget || svc.Max > homeTarget || exact*8 < 150_000_000*10 {
		t.Errorf("direction %d missed home target", d)
	}
}

// Keep the previously reported holdouts reproducible. These application
// schedules are independent of flight credit and the shared regression suite.
func TestAlternatingWrites(t *testing.T) {
	for _, grid := range []time.Duration{time.Millisecond, 250 * time.Microsecond} {
		for _, store := range []time.Duration{40, 42, 45} {
			for _, first := range []time.Duration{19, 21} {
				for _, aligned := range []bool{false, true} {
					trial := writeTrial{grid, 20 * time.Millisecond, store * time.Millisecond, aligned, block, first * time.Millisecond}
					t.Run(fmt.Sprintf("%s/store%d/period20/first%d/aligned=%t", grid, store, first, aligned), trial.run)
				}
			}
		}
	}
}

func TestAdditionalGrid(t *testing.T) {
	const grid = 500 * time.Microsecond
	for _, store := range []time.Duration{41, 43, 44} {
		for _, period := range []time.Duration{23, 21, 20} {
			for _, aligned := range []bool{false, true} {
				units := []int{block}
				if period == 20 {
					units = append(units, block/2)
				}
				for _, unit := range units {
					trial := writeTrial{grid, period * time.Millisecond, store * time.Millisecond, aligned, unit, 0}
					t.Run(fmt.Sprintf("%s/store%d/period%d/aligned=%t/unit=%d", grid, store, period, aligned, unit), trial.run)
				}
			}
		}
	}
}
