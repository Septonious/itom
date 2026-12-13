package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

const sharedLoad = 30 * time.Second

type sharedWrite struct {
	ready, admitted, confirmed time.Duration
	bytes                      uint64
	cohort                     int
}

type sharedQueue struct {
	timed    bool
	app      [5][]sharedWrite
	next     [5]int
	spans    [][]sharedWrite
	commands [3]int
	pending  [8]exchange
}

func sharedOffers(period time.Duration, device int) *sharedQueue {
	a := new(sharedQueue)
	// Stagger the four bulk streams without tying their next release
	// to a controller grant or a physical command completion.
	for i := range 4 {
		for at := time.Duration(i) * period / 4; at < sharedLoad; at += period {
			a.app[i] = append(a.app[i], sharedWrite{ready: at, bytes: 64 << 10})
		}
	}
	// Alternate which user sees a light burst. The other remains busy.
	for k, bps := range []uint64{500000, 2000000} {
		start := (5 + time.Duration(12*k+6*device)) * time.Second
		total := 3 * bps / 8
		for sent := uint64(0); sent < total; {
			n := min(uint64(1024), total-sent)
			sent += n
			at := start + time.Duration((sent*8*uint64(time.Second)+bps-1)/bps)
			a.app[4] = append(a.app[4], sharedWrite{ready: at, bytes: n, cohort: k + 1})
		}
	}
	return a
}

func (a *sharedQueue) issue(t *testing.T, b *bidirectional, d estimate.Direction, device, width int, hold time.Duration) {
	var sizes [5][conductor.MaxStreamWrites]uint64
	for b.now >= b.retry[d] {
		var heads [5]conductor.StreamHead
		var since [5]time.Duration
		ready := false
		for i, app := range a.app {
			z := app[a.next[i]:]
			if len(z) == 0 || z[0].ready > b.now || b.outstanding[d][i] >= 16 {
				continue
			}
			n := 0
			for _, x := range z {
				if n == width || x.cohort != z[0].cohort || x.ready > b.now {
					break
				}
				sizes[i][n] = x.bytes
				n++
				if x.bytes == 64<<10 {
					break
				}
			}
			hi := 4*device + len(a.spans)%4
			heads[i] = conductor.StreamHead{Preferred: hi, Lengths: sizes[i][:n]}
			since[i] = z[0].ready
			ready = true
		}
		if !ready {
			return
		}
		var slot int
		var g conductor.StreamGrant
		var retry time.Duration
		var err error
		if a.timed {
			slot, g, retry, err = b.owner.BeginTimedStreams(1, d, heads[:], since[:], b.now)
		} else {
			slot, g, retry, err = b.owner.BeginReadyStreams(1, d, heads[:], b.now)
		}
		b.retry[d] = retry
		if err == conductor.ErrBusy {
			return
		}
		if err != nil || slot < 0 || g.Writes < 1 || g.Writes > len(heads[slot].Lengths) {
			t.Fatal("offer", slot, g, err)
		}
		path := g.Ticket.Path()
		if path/4 != device || a.pending[path].due != 0 {
			t.Fatal("writer conflict", device, path)
		}
		a.pending[path] = exchange{ticket: g.Ticket, due: b.now + hold}
		unit := a.app[slot][a.next[slot] : a.next[slot]+g.Writes]
		var n uint64
		for j := range unit {
			n += unit[j].bytes
			unit[j].admitted = b.now
		}
		if n != g.Bytes {
			t.Fatal("length")
		}
		s := &b.stats[0][d]
		e := exchange{ticket: g.Ticket, started: b.now, ready: unit[0].ready, dir: d, path: slot, n: n, index: s.attempts}
		a.next[slot] += g.Writes
		a.spans = append(a.spans, unit)
		a.commands[unit[0].cohort]++
		b.send(t, &e)
		b.events = append(b.events, e)
		b.outstanding[d][slot]++
		s.offered += n
		s.attempts++
	}
}

type sharedDevice struct {
	bidirectional
	q [2]*sharedQueue
}

func (v *sharedDevice) progress(t *testing.T, now time.Duration) {
	v.now = now
	if v.phase+1 < len(v.campaign.Scenario.Phases) && now >= v.campaign.Scenario.Phases[v.phase+1].At {
		v.phase++
	}
	for _, e := range v.events {
		if e.observer || e.hop != 4 || e.due > now {
			continue
		}
		group := v.q[e.dir].spans[e.index]
		for k := range group {
			if group[k].confirmed != 0 || group[k].ready > group[k].admitted || group[k].admitted != e.started {
				t.Fatal("timing")
			}
			group[k].confirmed = now
		}
	}
	v.advance(t)
	for _, a := range v.q {
		for i, w := range a.pending {
			if w.due == 0 || w.due > now {
				continue
			}
			if err := v.owner.WriterDone(w.ticket, true, now); err != nil {
				t.Fatal(err)
			}
			a.pending[i] = exchange{}
		}
	}
	if now > 0 && now%conductor.MinTick == 0 {
		if _, err := v.owner.Tick(1, now); err != nil {
			t.Fatal(err)
		}
	}
}

func (v *sharedDevice) report(t *testing.T, device int) {
	if len(v.events) != 0 {
		t.Fatal("incomplete drain")
	}
	for d, a := range v.q {
		var samples [3][]time.Duration
		var waits [3]time.Duration
		var offered uint64
		for _, w := range a.pending {
			if w.due != 0 {
				t.Fatal("unfinished writer")
			}
		}
		for i, stream := range a.app {
			if v.outstanding[d][i] != 0 || a.next[i] != len(stream) {
				t.Fatal("incomplete input")
			}
			var frontier time.Duration
			for _, x := range stream {
				if x.confirmed <= x.admitted {
					t.Fatal("missing write")
				}
				frontier = max(frontier, x.confirmed)
				samples[x.cohort] = append(samples[x.cohort], frontier-x.ready)
				waits[x.cohort] = max(waits[x.cohort], x.admitted-x.ready)
				offered += x.bytes
			}
		}
		s := v.stats[0][d]
		if s.offered != offered || s.confirmed != offered || s.received != offered || s.expired != 0 ||
			len(s.samples) != 120 || s.attempts != len(a.spans) {
			t.Fatal("incomplete timeline")
		}
		at, n, err := q.MinimumWindow(5*time.Second, sharedLoad, 10*time.Second, v.sinks[d])
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("SINK device=%d dir=%d bytes=%d worst=%d at_ns=%d", device, d, offered, n, at)
		for i, r := range samples {
			dist, err := q.RTT(r)
			if err != nil {
				t.Fatal(err)
			}
			late := 0
			for _, v := range r {
				if v > homeTarget {
					late++
				}
			}
			t.Logf("SHARED device=%d dir=%d role=%d attempted=%d lost=0 late=%d commands=%d wait_ns=%d rtt=%+v", device, d, i, len(r), late, a.commands[i], waits[i], dist)
		}
	}
}

func runSharedDevices(t *testing.T, period, hold time.Duration, width int, reverse, timed bool) {
	c, err := q.HomeCampaign("plus", 1, 60*time.Second, 40*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	c.Workloads = []q.Workload{{Until: sharedLoad, Kind: "bulk"}}
	var links [2]*q.VirtualLink
	for i, phases := range [][]q.LinkPhase{c.Scenario.Phases, c.PeerPhases} {
		scenario := c.Scenario
		scenario.Phases = phases
		links[i], err = q.NewVirtualLink(scenario)
		if err != nil {
			t.Fatal(err)
		}
	}
	budget := conductor.ProfileBudget{Count: 15, Sockets: 32}
	for i := range budget.Count {
		budget.PerAccount[i] = 4
	}
	p, err := conductor.NewProfile(budget)
	if err != nil {
		t.Fatal(err)
	}
	var demand conductor.ProfileDemand
	for i := range 2 {
		demand[i] = conductor.AccountDemand{User: i, Generation: 1, Target: 4, Allowed: 0x7fff}
	}
	if err = p.Reconcile(p.Revision(), demand, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	var devices [2]sharedDevice
	for i := range devices {
		f, err := p.Attach(p.Revision(), i, 0, conductor.Config{Accounts: 15, Unit: 64 << 10, Ceiling: 2 << 20, Target: homeTarget})
		if err != nil {
			t.Fatal(err)
		}
		devices[i].bidirectional = bidirectional{owner: f, campaign: c, links: links, quantum: time.Millisecond, stats: make([][2]segmentStats, 1), bySecond: make([][2]uint64, 60), sinks: new([2][]q.Arrival)}
		for d := range devices[i].q {
			devices[i].q[d] = sharedOffers(period, i)
			devices[i].q[d].timed = timed
		}
	}
	for range 8 {
		h, err := p.ReserveNext(p.Revision(), 2)
		if err != nil || p.Verified(h.Owner) != nil || h.Account/4 != h.Device {
			t.Fatal("reservation", err)
		}
		for d := range 2 {
			w, err := devices[h.Device].owner.BindAccountWriter(h.Owner, estimate.Direction(d), 0)
			if err != nil || w.SetReady(true, 0) != nil {
				t.Fatal("binding", err)
			}
		}
	}
	order := [2]int{0, 1}
	if reverse {
		order = [2]int{1, 0}
	}
	var seq uint64
	for now := time.Duration(0); now < 60*time.Second; now += time.Millisecond {
		for _, i := range order {
			v := &devices[i]
			v.seq = seq
			v.progress(t, now)
			seq = v.seq
		}
		for _, i := range order {
			v := &devices[i]
			v.seq = seq
			for d, a := range v.q {
				dir := estimate.Direction(d)
				if now < sharedLoad {
					v.offer(t, 0, dir, c.Workloads[0], q.Offer{})
				}
				a.issue(t, &v.bidirectional, dir, i, width, hold)
			}
			seq = v.seq
		}
	}
	for i := range devices {
		devices[i].report(t, i)
	}
	if v := p.Snapshot(); v.Sockets != 32 || v.Usable != (conductor.Assignments{15, 240}) {
		t.Fatal("unexpected reassignment")
	}
}

func TestSharedDevices(t *testing.T) {
	sharedMatrix(t, []int{40, 32, 24}, []int{12, 20}, []int{1, 8, 16})
}

func TestSharedDevicesStress(t *testing.T) {
	sharedMatrix(t, []int{36, 28, 25, 23}, []int{15, 18, 21}, []int{8, 16})
}

func sharedMatrix(t *testing.T, periods, holds, widths []int) {
	for _, period := range periods {
		for _, hold := range holds {
			for _, width := range widths {
				for _, reverse := range []bool{false, true} {
					for _, timed := range []bool{false, true} {
						if width == 1 && timed {
							continue
						}
						t.Run(fmt.Sprintf("period%d/hold%d/width%d/reverse%t/timed%t", period, hold, width, reverse, timed), func(t *testing.T) {
							runSharedDevices(t, time.Duration(period)*time.Millisecond, time.Duration(hold)*time.Millisecond, width, reverse, timed)
						})
					}
				}
			}
		}
	}
}

func TestSharedDevicesValidation(t *testing.T) {
	sharedMatrix(t, []int{29, 26, 22}, []int{14, 19, 22}, []int{8, 16})
}
