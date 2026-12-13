package conductor_test

import (
	"fmt"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
	"testing"
	"time"
)

// Two light/idle cycles after the initial idle period. Source slots stay
// ordered through a backlog. Never combine writes across a phase boundary.
const burstPhases = 17

type commandTimes [8]int

type burstWrite struct {
	ready, received time.Duration
	phase, path     int
	bytes           uint64
}
type burstRange struct{ slot, first, end int }
type burstQueue struct {
	streams        [8][]burstWrite
	next           [8]int
	cursor, issued int
	ranges         [][]burstRange
}

func burstOffers(c q.Campaign) *burstQueue {
	a := &burstQueue{ranges: make([][]burstRange, len(c.Workloads))}
	for i, w := range c.Workloads[:burstPhases] {
		if w.Kind != "light" {
			continue
		}
		total := uint64((w.Until-w.At)/time.Millisecond) * w.Up.OfferedBPS / 8000
		for pos, j := uint64(0), 0; pos < total; j++ {
			size := min(w.UnitBytes, total-pos)
			pos += size
			ready := w.At + time.Duration((pos*8000-1)/w.Up.OfferedBPS)*time.Millisecond
			src := j % w.Up.Streams
			a.streams[src] = append(a.streams[src], burstWrite{ready: ready, phase: i, bytes: size})
		}
	}
	return a
}

// A successful command advances one source. Never wait to fill a batch,
// cross a burst boundary or consume a later application offset first.
func (a *burstQueue) issue(t *testing.T, b *bidirectional, d estimate.Direction, command commandTimes, width int, done *[2][8]exchange) {
	for b.now >= b.retry[d] {
		// Keep a separate rotation as an oracle. Only the width-one
		// control uses it to select a command.
		slot := -1
		var sizes [8][conductor.MaxStreamWrites]uint64
		var offers [8]conductor.StreamHead
		for j := range a.streams {
			i := (a.cursor + j) % len(a.streams)
			queue := a.streams[i][a.next[i]:]
			if len(queue) == 0 || queue[0].ready > b.now || b.outstanding[d][i] >= 16 {
				continue
			}
			if slot == -1 {
				slot = i
			}
			count := 0
			for _, h := range queue {
				if count == width || h.phase != queue[0].phase || h.ready > b.now {
					break
				}
				sizes[i][count] = h.bytes
				count++
			}
			offers[i] = conductor.StreamHead{Preferred: a.issued % 8, Lengths: sizes[i][:count]}
		}
		if slot < 0 {
			return
		}
		i := a.next[slot]
		heads := a.streams[slot][i:]
		phase := heads[0].phase
		var g conductor.StreamGrant
		var err error
		if width == 1 {
			g.Ticket, b.retry[d], err = b.owner.BeginAvailable(1, d, a.issued%8, heads[0].bytes, b.now)
			g.Writes, g.Bytes = 1, heads[0].bytes
		} else {
			var selected int
			selected, g, b.retry[d], err = b.owner.BeginReadyStreams(1, d, offers[:], b.now)
			if (err == nil && selected != slot) || (err != nil && selected != -1) {
				t.Fatal("unexpected stream", selected, slot, err)
			}
		}
		if err == conductor.ErrBusy {
			return
		}
		if err != nil || g.Writes < 1 || g.Writes > len(offers[slot].Lengths) {
			t.Fatal("invalid admission", err)
		}
		var expected uint64
		for _, x := range heads[:g.Writes] {
			expected += x.bytes
		}
		if expected != g.Bytes || done[d][g.Ticket.Path()].due != 0 {
			t.Fatal("byte or writer mismatch")
		}
		done[d][g.Ticket.Path()] = exchange{ticket: g.Ticket, due: b.now + time.Duration(command[g.Ticket.Path()])*time.Millisecond}
		s := &b.stats[phase][d]
		e := exchange{ticket: g.Ticket, started: b.now, ready: heads[0].ready, dir: d, path: slot, n: g.Bytes, index: s.attempts, phase: phase}
		a.ranges[phase] = append(a.ranges[phase], burstRange{slot, i, i + g.Writes})
		b.send(t, &e)
		b.events = append(b.events, e)
		b.outstanding[d][slot]++
		s.offered += g.Bytes
		s.attempts++
		a.issued++
		a.next[slot] += g.Writes
		a.cursor = (slot + 1) % len(a.streams)
	}
}

func (a *burstQueue) report(t *testing.T, b *bidirectional, d int) {
	replies := make([][]time.Duration, len(b.stats))
	var all, idle, loaded []time.Duration
	var perPath, perStream [8][]time.Duration
	for j, queue := range a.streams {
		if a.next[j] != len(queue) {
			t.Fatal("unissued work")
		}
		var ordered time.Duration
		for _, e := range queue {
			if e.received <= e.ready {
				t.Fatal("missing receipt")
			}
			ordered = max(ordered, e.received)
			rtt := ordered - e.ready
			replies[e.phase] = append(replies[e.phase], rtt)
			all = append(all, rtt)
			perPath[e.path] = append(perPath[e.path], rtt)
			perStream[j] = append(perStream[j], rtt)
		}
	}
	for i, w := range b.campaign.Workloads[:burstPhases] {
		probes := b.stats[i][d].samples
		if len(probes) != int((w.Until-w.At)/conductor.MinTick) {
			t.Fatal("missing probes")
		}
		if w.Kind != "light" {
			idle = append(idle, probes...)
			continue
		}
		loaded = append(loaded, probes...)
		s := b.stats[i][d]
		expected := 3 * w.Up.OfferedBPS / 8
		if s.offered != expected || s.received != expected || s.confirmed != expected || s.expired != 0 || len(replies[i]) != int((expected+1023)/1024) {
			t.Fatal("incomplete burst", i, d)
		}
		dist, err := q.RTT(replies[i])
		if err != nil {
			t.Fatal(err)
		}
		late := 0
		for _, v := range replies[i] {
			if v > homeTarget {
				late++
			}
		}
		t.Logf("BURST phase=%d dir=%d bps=%d streams=%d attempted=%d lost=0 late=%d commands=%d sink=%d rtt=%+v", i, d, w.Up.OfferedBPS, w.Up.Streams, len(replies[i]), late, s.attempts, s.inWindow, dist)
	}
	report := func(group string, samples []time.Duration) {
		dist, err := q.RTT(samples)
		if err != nil {
			t.Fatal(group, err)
		}
		late := 0
		for _, x := range samples {
			if x > homeTarget {
				late++
			}
		}
		t.Logf("SERIES dir=%d group=%s attempted=%d lost=0 late=%d rtt=%+v", d, group, len(samples), late, dist)
	}
	report("all", all)
	report("idle", idle)
	report("loaded", loaded)
	for path, v := range perPath {
		report(fmt.Sprintf("account%d", path+1), v)
		report(fmt.Sprintf("stream%d", path+1), perStream[path])
	}

}

func TestStreamBursts(t *testing.T) {
	type trial struct {
		name  string
		times commandTimes
	}
	trials := []trial{
		{"mixed", commandTimes{20, 20, 20, 20, 40, 40, 120, 120}},
		{"spread", commandTimes{40, 60, 80, 100, 120, 140, 160, 180}},
	}
	for _, ms := range []int{10, 20, 40, 80, 120} {
		var fixed commandTimes
		for i := range fixed {
			fixed[i] = ms
		}
		trials = append(trials, trial{fmt.Sprintf("cmd%d", ms), fixed})
	}
	for _, v := range trials {
		for _, width := range []int{1, 8, 16} {
			t.Run(fmt.Sprintf("%s/width%d", v.name, width), func(t *testing.T) { runBurstCycle(t, v.times, width) })
		}
	}
}

func runBurstCycle(t *testing.T, command commandTimes, width int) {
	c, err := q.HomeCampaign("plus", 1, 60*time.Second, 40*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	f, err := conductor.NewWriterFlight(1, 0, conductor.Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: homeTarget})
	if err != nil {
		t.Fatal(err)
	}
	b := &bidirectional{owner: f, campaign: c, quantum: time.Millisecond, stats: make([][2]segmentStats, len(c.Workloads)), bySecond: make([][2]uint64, c.Scenario.Duration/time.Second)}
	a := [2]*burstQueue{burstOffers(c), burstOffers(c)}
	for j, phases := range [][]q.LinkPhase{c.Scenario.Phases, c.PeerPhases} {
		scenario := c.Scenario
		scenario.Phases = phases
		b.links[j], err = q.NewVirtualLink(scenario)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 8 {
			w, err := f.BindWriter(1, estimate.Direction(j), i, 0)
			if err != nil || w.SetReady(true, 0) != nil {
				t.Fatal("bind", err)
			}
		}
	}
	var done [2][8]exchange
	phase := 0
	for b.now = 0; b.now < c.Scenario.Duration; b.now += b.quantum {
		if b.phase+1 < len(c.Scenario.Phases) && b.now >= c.Scenario.Phases[b.phase+1].At {
			b.phase++
		}
		if phase < burstPhases && b.now >= c.Workloads[phase].Until {
			phase++
		}
		for _, e := range b.events {
			if e.observer || e.hop != 4 || e.due > b.now {
				continue
			}
			x := a[e.dir]
			r := x.ranges[e.phase][e.index]
			for k := r.first; k < r.end; k++ {
				w := &x.streams[r.slot][k]
				if w.received != 0 || w.phase != e.phase || w.ready > e.started {
					t.Fatal("invalid release or duplicate")
				}
				w.received = b.now
				w.path = e.ticket.Path()
			}
		}
		b.advance(t)
		busy := false
		for d := range done {
			for j := range done[d] {
				w := &done[d][j]
				if w.due == 0 {
					continue
				}
				if w.due > b.now {
					busy = true
					continue
				}
				if err := f.WriterDone(w.ticket, true, b.now); err != nil {
					t.Fatal(err)
				}
				*w = exchange{}
			}
		}
		if b.now > 0 && b.now%conductor.MinTick == 0 {
			if _, err := f.Tick(1, b.now); err != nil {
				t.Fatal(err)
			}
		}
		for d, x := range a {
			if phase < burstPhases {
				b.offer(t, phase, estimate.Direction(d), c.Workloads[phase], q.Offer{})
			}
			x.issue(t, b, estimate.Direction(d), command, width, &done)
		}
		if phase == burstPhases && len(b.events) == 0 && !busy {
			break
		}
	}
	if b.now >= c.Scenario.Duration {
		t.Fatal("did not drain")
	}
	for d, x := range a {
		x.report(t, b, d)
	}
}
