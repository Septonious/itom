package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

// Four logical sources share the same physical writer pool in both
// comparison arms. Keep the standard cellular simulation independent.
type cellGrantTrial struct {
	initial, minimum int
	command, setup   time.Duration
	light            *lightStream
}

const cellUnit = 16 << 10

type cellGrantStats struct {
	owners, floor, ending, opens, joins, peak int
	ticks, socketTicks, peakSockets           int
	cuts, restores, expansions                int
	firstCut, firstRestore                    time.Duration
}

// Match the scheduler's single terminal event. A lost packet can only be
// observed after the local deadline. Late arrivals after expiry still reach
// the sink and must not alter the estimator a second time.
func (a cellGrantTrial) advance(t *testing.T, b *bidirectional, d *allocatedDevice, bands *cellBands) {
	for _, e := range b.events {
		if !e.observer && b.now >= e.due && (e.dropped || e.hop == 4) {
			if e.phase == 2 {
				bands.record(t, e, b.now)
			} else if e.phase == 1 && a.light != nil {
				a.light.finish(t, e, b.now)
			}
		}
		if e.observer || e.expired {
			continue
		}
		if e.hop == 4 && !e.dropped && b.now >= e.due {
			d.receive(t, e, b.now)
			continue
		}
		if b.now-e.started < receiptDeadline {
			continue
		}
		d.receipts[e.dir]++
		if ok, err := d.model.Fold(estimate.Observation{Generation: 1, Direction: e.dir, Kind: estimate.VerifiedDelivery, Phase: estimate.Loaded,
			At: b.now, Sequence: d.receipts[e.dir], Outcome: estimate.Timeout, LiteralBytes: e.n}); !ok || err != nil {
			t.Fatal("timeout estimator", err)
		}
	}
	b.advance(t)
	d.advance(t, b.now)
}

// The fixed-rate light phase keeps its real ready times, including a final
// short write. Finish issuing any delayed light units ahead of the bulk
// phase. The saturated source releases its next head on admission.
func (a cellGrantTrial) send(t *testing.T, b *bidirectional, d *allocatedDevice, dir estimate.Direction, phase int) uint64 {
	const scale = 8000 // bits per byte * ticks per second
	light := b.campaign.Workloads[1]
	if b.now < light.At {
		return 0
	}
	l := &b.stats[1][dir]
	elapsed := (min(b.now+time.Millisecond, light.Until) - light.At) / time.Millisecond
	offered := uint64(elapsed) * light.Up.OfferedBPS / scale
	for {
		i := phase
		if l.offered < offered {
			i = 1
		}
		w := b.campaign.Workloads[i]
		s := &b.stats[i][dir]
		n := w.UnitBytes
		if n == 0 {
			return 0
		}
		source := s.attempts % w.Up.Streams
		ready := max(w.At, s.next[source])
		pending := uint64(w.Up.Streams) * n
		if i == 1 {
			pending = offered - l.offered
			if pending < n {
				if b.now+time.Millisecond < light.Until || pending == 0 {
					return 0
				}
				n = pending
			}
			ready = light.At + time.Duration(((s.offered+n)*scale-1)/w.Up.OfferedBPS)*time.Millisecond
		}
		if b.now < b.retry[dir] || b.outstanding[dir][source] >= 16 {
			return pending
		}
		var k conductor.Ticket
		var retry time.Duration
		var err error
		if i == 1 && a.light != nil {
			k, n, retry, err = a.light.begin(t, d.flight, dir, s, light, n, pending, b.now)
		} else {
			k, retry, err = d.flight.BeginAvailable(1, dir, s.attempts%profileSize, n, b.now)
		}
		b.retry[dir] = retry
		if err == conductor.ErrBusy {
			return pending
		}
		if err != nil {
			t.Fatal(err)
		}
		o := &d.accounts[k.Path()]
		if o.done[dir] != 0 || d.profile.Retiring(o.token) || ready > b.now {
			t.Fatal("invalid owner or schedule")
		}
		o.commands[dir], o.done[dir] = k, b.now+a.command
		d.issued[dir][k.Path()]++
		d.totals[dir].WireBytes += n
		s.next[source] = b.now
		e := exchange{ticket: k, started: b.now, ready: ready, dir: dir, path: source, n: n, index: s.attempts, phase: i}
		if i == 2 && a.light != nil {
			a.light.age[dir].record(e.ready, e.started)
		}
		b.send(t, &e)
		b.events = append(b.events, e)
		b.outstanding[dir][source]++
		s.attempts++
		s.offered += n
	}
}

func (a cellGrantTrial) run(t *testing.T, c q.Campaign, bands *cellBands) (*bidirectional, cellGrantStats) {
	d := setupDevice(t, a.initial, max(a.minimum, 1), cellUnit, 256<<10)
	d.reconcile(t, 0, 0)
	var g cellGrantStats
	g.floor = a.initial
	b := &bidirectional{campaign: c, quantum: time.Millisecond, owner: d.flight, stats: make([][2]segmentStats, len(c.Workloads)), bySecond: make([][2]uint64, c.Scenario.Duration/time.Second)}
	for j, phases := range [][]q.LinkPhase{c.Scenario.Phases, c.PeerPhases} {
		s := c.Scenario
		s.Phases = phases
		link, err := q.NewVirtualLink(s)
		if err != nil {
			t.Fatal(err)
		}
		b.links[j] = link
	}
	var pending [2]uint64
	for i, w := range c.Workloads {
		if w.Up != w.Down {
			t.Fatal("requires paired offers")
		}
		for b.now = w.At; b.now < w.Until; b.now += b.quantum {
			if b.phase+1 < len(c.Scenario.Phases) && b.now >= c.Scenario.Phases[b.phase+1].At {
				b.phase++
			}
			a.advance(t, b, d, bands)
			if b.now > 0 && b.now%conductor.MinTick == 0 {
				prev := d.target
				d.decide(t, b.now, pending, allocationTrial{adapt: a.minimum != 0, setup: a.setup})
				switch {
				case d.target < prev:
					g.cuts++
					if g.firstCut == 0 {
						g.firstCut = b.now
					}
				case d.target > prev && prev < paths:
					g.restores++
					if g.firstRestore == 0 {
						g.firstRestore = b.now
					}
				case d.target > prev:
					g.expansions++
				}
				if w.Kind == "bulk" {
					g.floor = min(g.floor, d.usable)
					g.ending = d.usable
					g.owners += d.usable
					g.ticks++
					s := d.profile.Snapshot()
					g.socketTicks += s.Sockets
					g.peakSockets = max(g.peakSockets, s.Sockets)
				}
			}
			for dir := estimate.Upload; dir <= estimate.Download; dir++ {
				b.offer(t, i, dir, w, q.Offer{})
				pending[dir] = a.send(t, b, d, dir, i)
				if pending[dir] == 0 {
					d.busy[dir] = false
				}
			}
		}
	}
	g.opens, g.joins, g.peak = d.opened, d.joined, d.peak
	if len(b.events) > 0 || g.ticks != 160 {
		t.Fatal("incomplete campaign")
	}
	light := c.Workloads[1]
	total := uint64(light.Until-light.At) * light.Up.OfferedBPS / uint64(8*time.Second)
	for dir := range 2 {
		if b.stats[1][dir].offered != total || (a.light == nil && total != 312500) {
			t.Fatal("light phase incomplete")
		}
		var delivered, submitted uint64
		for _, x := range b.stats {
			submitted += uint64(x[dir].attempts)
			delivered += x[dir].confirmed
		}
		if d.receipts[dir] != submitted || d.totals[dir].DeliveredBytes > delivered {
			t.Fatal("terminal accounting")
		}
	}
	d.plan(t, 0)
	d.reconcile(t, c.Scenario.Duration, 0)
	if d.profile.Snapshot().Sockets != 0 || d.profile.Detach(d.profile.Revision(), d.flight) != nil {
		t.Fatal("leaked owner")
	}
	return b, g
}

func TestCellGrants(t *testing.T) {
	runCellGrants(t, []int{20, 100}, 500, 1, 16)
}

func TestCellGrantsValidation(t *testing.T) {
	runCellGrants(t, []int{60, 120}, 750, 4001, 4032)
}

func runCellGrants(t *testing.T, commands []int, setup int, first, last int64) {
	cfg := conductor.Config{Accounts: 4, Unit: cellUnit, Ceiling: 256 << 10, Target: homeTarget}
	refs := make(map[int64][2]cellResult)
	for seed := first; seed <= last; seed++ {
		c, err := q.VariableCellularCampaign("plus", seed)
		if err != nil {
			t.Fatal(err)
		}
		b := simulate(t, c, cfg, time.Millisecond, fixedDepth)
		refs[seed] = b.cellular(t, fixedDepth)
	}
	for _, ms := range commands {
		for _, limits := range [][2]int{{4, 0}, {8, 0}, {8, 1}, {8, 2}, {8, 4}} {
			trial := cellGrantTrial{initial: limits[0], minimum: limits[1], command: time.Duration(ms) * time.Millisecond, setup: time.Duration(setup) * time.Millisecond}
			t.Run(fmt.Sprintf("command%d/start%d/min%d", ms, trial.initial, trial.minimum), func(t *testing.T) {
				var pooled cellSeries
				var bands cellBands
				for seed := first; seed <= last; seed++ {
					c, err := q.VariableCellularCampaign("plus", seed)
					if err != nil {
						t.Fatal(err)
					}
					b, g := trial.run(t, c, &bands)
					actual := b.cellular(t, policy("grants"))
					pooled.record(t, b)
					t.Logf("OWN seed=%d %+v", seed, g)
					for dir, r := range actual {
						s := b.stats[2][dir]
						dist, err := q.RTT(s.queued)
						if err != nil {
							t.Fatal(err)
						}
						late := 0
						for _, delay := range s.queued {
							if delay > probeDeadline {
								late++
							}
						}
						ref := refs[seed][dir]
						// Keep the permanent cellular comparison unchanged:
						// useful bytes and final five seconds separately,
						// plus observer tails and all missing/late replies.
						miss := r.useful*10 < ref.useful*7 || r.tail*10 < ref.tail*7 || r.rtt.P95*2 >= ref.rtt.P95 || (r.late+r.lost)*2 >= ref.late+ref.lost
						t.Logf("SENDER seed=%d dir=%d attempted=%d lost=%d late=%d rtt=%+v miss=%t", seed, dir, s.attempts, s.lostData+s.lostReceipt, late, dist, miss)
						if miss {
							t.Errorf("cell grant miss seed=%d dir=%d", seed, dir)
						}
					}
				}
				pooled.report(t)
				bands.report(t, &pooled)
			})
		}
	}
}
