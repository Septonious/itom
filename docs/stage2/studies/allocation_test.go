package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

const profileSize = 15

// Exercise real scheduler reservations on a synthetic device. Writer
// availability is external service, never supplied to the controller.
// Preserve the eight independent application sources and their order.
type allocationTrial struct {
	writeTrial
	gap, setup time.Duration
	adapt      bool
}

type allocationOwner struct {
	token    conductor.AccountOwner
	ready    time.Duration
	writers  [2]*conductor.Writer
	done     [2]time.Duration
	commands [2]conductor.Ticket
}

type allocatedDevice struct {
	flight                               *conductor.Flight
	profile                              *conductor.Profile
	policy                               conductor.DemandControl
	model                                *estimate.Estimator
	snapshot                             estimate.NetworkModel
	accounts                             [profileSize]allocationOwner
	totals                               [2]estimate.Counters
	busy                                 [2]bool
	receipts                             [2]uint64
	issued                               [2][profileSize]int
	target, usable, peak, opened, joined int
	firstExpansion, firstUse             time.Duration
	usableTicks                          [profileSize + 1]int
}

func (d *allocatedDevice) plan(t *testing.T, target int) {
	r := conductor.ProfileDemand{{User: 0, Generation: 1, Target: target, Allowed: 1<<profileSize - 1}}
	if err := d.profile.Reconcile(d.profile.Revision(), r, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	d.target = target
}

func newAllocatedDevice(t *testing.T) *allocatedDevice {
	return setupDevice(t, paths, 1, block, 4<<20)
}

func setupDevice(t *testing.T, initial, minimum int, unit, ceiling uint64) *allocatedDevice {
	var err error
	d := new(allocatedDevice)
	b := conductor.ProfileBudget{Count: profileSize, Sockets: profileSize * 4}
	for i := range profileSize {
		b.PerAccount[i] = 4
	}
	d.profile, err = conductor.NewProfile(b)
	if err != nil {
		t.Fatal(err)
	}
	d.policy, err = conductor.NewDemandControl(1, minimum, profileSize)
	if err != nil {
		t.Fatal(err)
	}
	d.plan(t, initial)
	d.flight, err = d.profile.Attach(d.profile.Revision(), 0, 0, conductor.Config{Accounts: profileSize, Unit: unit, Ceiling: ceiling, Target: homeTarget})
	if err != nil {
		t.Fatal(err)
	}
	d.model, err = estimate.NewEstimator(1, 1, 500*time.Millisecond, conductor.MinTick, 500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	for direction := estimate.Upload; direction <= estimate.Download; direction++ {
		d.busy[direction] = true
		if ok, err := d.model.FoldCounters(estimate.CounterSample{Generation: 1, Direction: direction, Window: ceiling}); !ok || err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func (d *allocatedDevice) reconcile(t *testing.T, at, setup time.Duration) {
	// This single-user trial has an unrestricted contiguous inventory.
	// Check that assumption against the actual published plan every tick.
	s := d.profile.Snapshot()
	if s.Plan.Granted(0) != conductor.Accounts(1)<<d.target-1 {
		t.Fatal("incorrect grant")
	}
	for i := range d.accounts {
		o := &d.accounts[i]
		if o.token != (conductor.AccountOwner{}) && d.profile.Retiring(o.token) {
			if err := d.profile.Joined(o.token); err == conductor.ErrBusy {
				continue
			} else if err != nil {
				t.Fatal(err)
			}
			d.joined++
			*o = allocationOwner{}
		}
		if i >= d.target {
			continue
		}
		if o.token == (conductor.AccountOwner{}) {
			var err error
			o.token, err = d.profile.Reserve(d.profile.Revision(), 0, i)
			if err != nil {
				t.Fatal(err)
			}
			o.ready = at + setup
			d.opened++
		}
		if o.writers[0] != nil || at < o.ready {
			continue
		}
		if err := d.profile.Verified(o.token); err != nil {
			t.Fatal(err)
		}
		for j := range o.writers {
			w, err := d.flight.BindAccountWriter(o.token, estimate.Direction(j), at)
			if err != nil || w.SetReady(true, at) != nil {
				t.Fatal("bind", err)
			}
			o.writers[j] = w
		}
	}
	s = d.profile.Snapshot()
	if s.Sockets > 4*profileSize || s.Sockets != 4*(d.opened-d.joined) {
		t.Fatal("socket mismatch")
	}
	d.usable = s.Usable[0].Count()
	d.peak = max(d.peak, d.usable)
}

func (d *allocatedDevice) advance(t *testing.T, now time.Duration) {
	for i := range d.accounts {
		o := &d.accounts[i]
		for j, due := range o.done {
			if due != 0 && now >= due {
				if err := d.flight.WriterDone(o.commands[j], true, now); err != nil {
					t.Fatal(err)
				}
				o.done[j] = 0
			}
		}
	}
}

func (d *allocatedDevice) receive(t *testing.T, e exchange, now time.Duration) {
	d.receipts[e.dir]++
	o := estimate.Observation{Generation: 1, Direction: e.dir, Kind: estimate.VerifiedDelivery, Phase: estimate.Loaded,
		At: now, Sequence: d.receipts[e.dir], Outcome: estimate.Measured, Duration: now - e.started, LiteralBytes: e.n}
	if ok, err := d.model.Fold(o); !ok || err != nil {
		t.Fatal(err)
	}
	c := &d.totals[e.dir]
	c.DeliveredBytes += e.n
	c.Completed[estimate.ClassifyLiteral(e.n)]++
	c.CompletedLiteralBytes[estimate.ClassifyLiteral(e.n)] += e.n
	if e.ticket.Path() >= paths && d.firstUse == 0 {
		d.firstUse = now
	}
}

func (d *allocatedDevice) decide(t *testing.T, now time.Duration, pending [2]uint64, a allocationTrial) {
	tick, err := d.flight.Tick(1, now)
	if err != nil {
		t.Fatal(err)
	}
	for j, v := range tick.Directions {
		s := estimate.CounterSample{Generation: 1, At: now, Direction: estimate.Direction(j), Totals: d.totals[j], Pending: pending[j], InFlight: v.InFlight, Window: v.Limit, Busy: d.busy[j]}
		if ok, err := d.model.FoldCounters(s); !ok || err != nil {
			t.Fatal(err)
		}
		d.busy[j] = true
	}
	if err := d.model.ModelInto(now, &d.snapshot); err != nil {
		t.Fatal(err)
	}
	control, _, err := d.policy.Next(tick, d.snapshot, d.usable)
	if err != nil {
		t.Fatal(err)
	}
	if a.adapt && now < load {
		if control.Target() != d.target {
			d.plan(t, control.Target())
			if d.target > paths && d.firstExpansion == 0 {
				d.firstExpansion = now
			}
		}
		d.policy = control
	}
	d.reconcile(t, now, a.setup)
}

func (a allocationTrial) run(t *testing.T) {
	c, err := q.HomeCampaign("plus", 1, load, a.store)
	if err != nil {
		t.Fatal(err)
	}
	c.Workloads = []q.Workload{{Until: load, Kind: "bulk"}}
	d := newAllocatedDevice(t)
	d.reconcile(t, 0, 0)
	b := bidirectional{campaign: c, quantum: a.grid, paced: true, owner: d.flight,
		stats: make([][2]segmentStats, 1), bySecond: make([][2]uint64, (load+drain)/time.Second)}
	for j, phases := range [][]q.LinkPhase{c.Scenario.Phases, c.PeerPhases} {
		s := c.Scenario
		s.Phases = phases
		b.links[j], err = q.NewVirtualLink(s)
		if err != nil {
			t.Fatal(err)
		}
	}
	blocks := int(load/a.period) * paths
	complete := [2][]time.Duration{make([]time.Duration, blocks), make([]time.Duration, blocks)}
	released := 0
	b.sinks = new([2][]q.Arrival)
	for b.now = 0; b.now < load+drain; b.now += a.grid {
		now := b.now
		if b.phase+1 < len(c.Scenario.Phases) && now >= c.Scenario.Phases[b.phase+1].At {
			b.phase++
		}
		for _, e := range b.events {
			if e.due > now || e.observer || e.hop != 4 {
				continue
			}
			if e.dropped || e.expired || complete[e.dir][e.index] != 0 {
				t.Fatal("lost, expired or duplicate receipt")
			}
			complete[e.dir][e.index] = now
			d.receive(t, e, now)
		}
		b.advance(t)
		d.advance(t, now)
		if now > 0 && now%conductor.MinTick == 0 {
			pending := [2]uint64{uint64(released-b.stats[0][0].attempts) * block, uint64(released-b.stats[0][1].attempts) * block}
			d.decide(t, now, pending, a)
		}
		if now < load {
			d.usableTicks[d.usable]++
		}
		for released < blocks && a.ready(released) <= now {
			released++
		}
		for dir := estimate.Upload; dir <= estimate.Download; dir++ {
			if now < load {
				b.offer(t, 0, dir, c.Workloads[0], q.Offer{})
			}
			s := &b.stats[0][dir]
			for s.attempts < released && b.retry[dir] <= now {
				i := s.attempts
				source := i % paths
				k, retry, err := d.flight.BeginAvailable(1, dir, source, block, now)
				b.retry[dir] = retry
				if err == conductor.ErrBusy {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				path := k.Path()
				o := &d.accounts[path]
				if o.done[dir] != 0 || d.profile.Retiring(o.token) {
					t.Fatal("ineligible writer")
				}
				o.commands[dir], o.done[dir] = k, now+a.gap
				d.issued[dir][path]++
				// The fixture's path field indexes the eight logical sources.
				// The ticket independently identifies the physical account.
				e := exchange{ticket: k, started: now, ready: a.ready(i), dir: dir, path: source, n: block, index: i}
				b.send(t, &e)
				b.events = append(b.events, e)
				b.outstanding[dir][source]++
				s.attempts++
				s.offered += block
				d.totals[dir].WireBytes += block
			}
			if s.attempts == released {
				d.busy[dir] = false
			}
		}
	}
	if len(b.events) != 0 || released != blocks {
		t.Fatal("incomplete drain", len(b.events))
	}
	open, joined := d.opened, d.joined
	d.plan(t, 0)
	d.reconcile(t, load+drain, 0)
	if d.profile.Snapshot().Sockets != 0 || d.flight == nil || d.profile.Detach(d.profile.Revision(), d.flight) != nil {
		t.Fatal("leaked owner")
	}
	t.Logf("GRANTS peak=%d opened=%d joined=%d expand=%v first_use=%v ticks=%v", d.peak, open, joined, d.firstExpansion, d.firstUse, d.usableTicks)
	b.verifyTimeline(t)
	for j, v := range complete {
		count := 0
		for _, n := range d.issued[j] {
			count += n
		}
		if count != blocks || int(d.receipts[j]) != blocks || d.totals[j].DeliveredBytes != uint64(blocks*block) {
			t.Fatal("accounting")
		}
		t.Logf("GRANTED dir=%d paths=%v", j, d.issued[j])
		a.report(t, j, b.stats[0][j], b.bySecond, v, b.sinks[j])
	}
}

func TestAllocationDemand(t *testing.T) {
	for _, grid := range []time.Duration{time.Millisecond, 250 * time.Microsecond} {
		for _, gap := range []int{12, 19, 20, 21} {
			for _, aligned := range []bool{false, true} {
				for _, setup := range []int{0, 250, 500, 1500} {
					w := writeTrial{grid: grid, store: 40 * time.Millisecond, aligned: aligned, unit: block, period: 20 * time.Millisecond}
					a := allocationTrial{w, time.Duration(gap) * time.Millisecond, time.Duration(setup) * time.Millisecond, setup != 0}
					t.Run(fmt.Sprintf("g%d/gap%d/aligned%t/setup%d", grid/time.Microsecond, gap, aligned, setup), a.run)
				}
			}
		}
	}
}

func TestAllocationHoldout(t *testing.T) {
	allocationProfiles(t, [][4]int{
		{42, 21, 0, 22}, {45, 21, 0, 22}, {42, 20, 19, 20}, {42, 20, 21, 20},
		{42, 20, 19, 21}, {45, 20, 21, 21},
	}, []int{0, 250, 500, 1500})
}

// Reserved for comparing a selected policy with the previous engine.
func TestAllocationValidation(t *testing.T) {
	allocationProfiles(t, [][4]int{
		{43, 22, 0, 23}, {44, 23, 0, 24}, {43, 20, 18, 20}, {44, 20, 22, 20},
		{43, 20, 18, 21}, {44, 20, 22, 21},
	}, []int{0, 750, 1000})
}

func allocationProfiles(t *testing.T, profiles [][4]int, setups []int) {
	for _, x := range profiles {
		store, period, first, gap := x[0], x[1], x[2], x[3]
		for _, aligned := range []bool{false, true} {
			for _, setup := range setups {
				w := writeTrial{grid: 500 * time.Microsecond, store: time.Duration(store) * time.Millisecond, period: time.Duration(period) * time.Millisecond, firstHalf: time.Duration(first) * time.Millisecond, aligned: aligned, unit: block}
				a := allocationTrial{w, time.Duration(gap) * time.Millisecond, time.Duration(setup) * time.Millisecond, setup != 0}
				t.Run(fmt.Sprintf("store%d/period%d/first%d/gap%d/aligned%t/setup%d", store, period, first, gap, aligned, setup), a.run)
			}
		}
	}
}
