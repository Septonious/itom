package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

// Simulate two access links at 1 ms and 500 µs resolution. A request takes two
// hops to its receiver. Its 64-byte receipt takes two hops back, sharing
// both queues with traffic in the other direction. Each publication
// incurs one store delay. No service rate is exposed to the controller.
type exchange struct {
	ticket                     conductor.Ticket
	ready, started, due        time.Duration
	dir                        estimate.Direction
	path, hop, phase           int
	n                          uint64
	observer, dropped, expired bool
	index                      int
}

type segmentStats struct {
	offered, received               uint64
	inWindow, tail                  uint64
	hops                            [2][2]uint64
	samples, data, queued           []time.Duration
	next                            [8]time.Duration
	attempts                        int
	probes                          []time.Duration
	lostData, lostReceipt, expired  int
	confirmed, missing, unconfirmed uint64
}
type bidirectional struct {
	campaign     q.Campaign
	links        [2]*q.VirtualLink
	owner        *conductor.Flight
	events       []exchange
	stats        [][2]segmentStats
	bySecond     [][2]uint64
	sinks        *[2][]q.Arrival // optional sink timeline for sub-second window checks
	perPath      [2][8][]time.Duration
	outstanding  [2][8]int
	seq          uint64
	now, quantum time.Duration
	paced, fixed bool
	phase        int
	retry        [2]time.Duration
}

func (b *bidirectional) send(t *testing.T, e *exchange) {
	sender := int(e.dir)
	if e.hop >= 2 {
		sender = 1 - sender
	}
	leg := q.Up
	if e.hop%2 == 1 {
		sender = 1 - sender
		leg = q.Down
	}
	n := e.n
	if e.hop >= 2 {
		n = 64
	}
	b.seq++
	// Keep each direction, phase, probe, data unit and hop distinct.
	// The logical draw is independent of other traffic on the link.
	key := uint64(e.phase+1)<<48 | uint64(e.dir)<<47 | uint64(e.index)<<2 | uint64(e.hop)
	if e.observer {
		key |= 1 << 46
	}
	b.stats[e.phase][e.dir].hops[sender][leg] += n
	v, err := b.links[sender].SubmitKeyed(b.seq, key, b.now, leg, n)
	if err != nil || v.Incomplete {
		t.Fatalf("link incomplete: %+v %v", v, err)
	}
	e.hop++
	if v.Dropped {
		e.dropped = true
		e.due = e.started + receiptDeadline
		if e.observer {
			e.due = b.now
		}
		return
	}
	e.due = v.Arrival
	if leg == q.Up {
		e.due += b.campaign.Scenario.Phases[b.phase].StoreDelay
	}
}

const receiptDeadline = 3 * time.Second

// Only a receipt or a local timeout reaches the scheduler. A timeout
// cannot erase an independent sink observation or authorize reuse.
func (b *bidirectional) settle(t *testing.T, e *exchange, outcome estimate.Outcome) {
	if err := b.owner.Finish(e.ticket, b.now, outcome); err != nil {
		t.Fatal(err)
	}
	b.outstanding[e.dir][e.path]--
	if outcome == estimate.Timeout {
		e.expired = true
		b.stats[e.phase][e.dir].expired++
	}
}

func (b *bidirectional) advance(t *testing.T) {
	keep := b.events[:0]
	for _, e := range b.events {
		s := &b.stats[e.phase][e.dir]
		if !e.observer && !e.expired && b.now-e.started >= receiptDeadline && (e.dropped || e.hop < 4 || e.due > b.now) {
			b.settle(t, &e, estimate.Timeout)
		}
		if e.due > b.now {
			keep = append(keep, e)
			continue
		}
		if e.dropped {
			if e.observer {
				s.probes[e.index] = -1
			} else if e.hop <= 2 {
				s.lostData++
				s.missing += e.n
			} else {
				s.lostReceipt++
				s.unconfirmed += e.n
			}
			continue
		}
		if e.hop == 2 && !e.observer {
			// Sink credit belongs to the actual arrival interval.
			s.received += e.n
			// Phase-specific rates reject both warm-up carry-in and drain
			// bytes, even though both still consume link service.
			until := b.campaign.Workloads[e.phase].Until
			if b.now < until {
				s.inWindow += e.n
				if b.now >= until-5*time.Second {
					s.tail += e.n
				}
			}
			b.bySecond[b.now/time.Second][e.dir] += e.n
			if b.sinks != nil {
				b.sinks[e.dir] = append(b.sinks[e.dir], q.Arrival{At: b.now, Bytes: e.n})
			}
		}
		if e.hop == 4 {
			elapsed := b.now - e.started
			if e.observer {
				s.samples = append(s.samples, elapsed)
				s.probes[e.index] = elapsed
			} else {
				if !e.expired {
					b.settle(t, &e, estimate.Measured)
				}
				s.confirmed += e.n
				s.data = append(s.data, elapsed)
				s.queued = append(s.queued, b.now-e.ready)
				b.perPath[e.dir][e.path] = append(b.perPath[e.dir][e.path], elapsed)
			}
			continue
		}
		b.send(t, &e)
		keep = append(keep, e)
	}
	b.events = keep
}

func (b *bidirectional) offer(t *testing.T, i int, d estimate.Direction, w q.Workload, offer q.Offer) {
	quantum := b.quantum
	bitsPerBytePerTick := uint64(8 * time.Second / quantum)
	at := b.now - w.At
	s := &b.stats[i][d]
	if at%conductor.MinTick == time.Millisecond {
		// Start one millisecond after each tick, behind the initial burst.
		// Qualification observers must wait for
		// shared wire service but use no application credit or controller input.
		e := exchange{dir: d, started: b.now, n: 64, observer: true, phase: i, index: len(s.probes)}
		s.probes = append(s.probes, 0)
		b.send(t, &e)
		b.events = append(b.events, e)
	}
	if offer.Streams == 0 || b.now < b.retry[d] {
		return
	}
	limit := uint64(at/quantum+1) * offer.OfferedBPS / bitsPerBytePerTick
	for offer.Saturated || s.offered < limit {
		n := w.UnitBytes
		if !offer.Saturated && limit-s.offered < n {
			if b.now+quantum != w.Until {
				return
			}
			n = limit - s.offered
		}
		path := int(s.offered / w.UnitBytes % uint64(offer.Streams))
		if b.outstanding[d][path] >= 16 {
			return
		}
		var ticket conductor.Ticket
		var err error
		if b.paced {
			ticket, b.retry[d], err = b.owner.BeginPaced(1, d, path, n, b.now)
		} else {
			ticket, err = b.owner.Begin(1, d, path, n, b.now)
		}
		if err == conductor.ErrBusy {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		// A saturated stream has one new unit ready as soon as its
		// previous unit is admitted. A light unit is ready on the tick
		// that produces its last byte, including a final partial unit.
		ready := max(w.At, s.next[path])
		if !offer.Saturated {
			ready = w.At + time.Duration(((s.offered+n)*bitsPerBytePerTick-1)/offer.OfferedBPS)*quantum
		}
		s.next[path] = b.now
		e := exchange{dir: d, path: path, ready: ready, started: b.now, n: n, ticket: ticket, phase: i, index: s.attempts}
		b.send(t, &e)
		b.outstanding[d][path]++
		b.events = append(b.events, e)
		s.attempts++
		s.offered += n
	}
}

const homeTarget = 200 * time.Millisecond

type homeResult struct {
	peak, observer     time.Duration
	queued             q.Distribution
	worst10, aligned10 uint64
}

func TestHomeSharedReturnPath(t *testing.T) {
	for _, step := range []time.Duration{time.Millisecond, 500 * time.Microsecond} {
		if testing.Short() && step < time.Millisecond {
			continue
		}
		for _, seconds := range []int{15, 60} {
			if testing.Short() && seconds == 60 {
				continue
			}
			t.Run(fmt.Sprintf("%ds/%s", seconds, step), func(t *testing.T) {
				baseline := runShared(t, seconds, step, budgetOnly)
				candidate := runShared(t, seconds, step, pacedBudget)
				if got := runShared(t, seconds, step, responsive); got != candidate {
					t.Errorf("responsive home regression: %+v vs %+v", got, candidate)
				}
				if candidate.queued.Max > homeTarget || candidate.queued.P95 >= baseline.queued.P95 {
					t.Errorf("queue-inclusive delay regressed: %+v vs %+v", candidate.queued, baseline.queued)
				}
				if candidate.peak > homeTarget || candidate.observer >= baseline.observer || candidate.peak >= baseline.peak || candidate.worst10*100 < baseline.worst10*99 ||
					candidate.aligned10*100 < baseline.aligned10*99 {
					t.Errorf("paced peak or throughput regression: %+v vs %+v", candidate, baseline)
				}
			})
		}
	}
}

// This is an admission regression, not the campaign's app probe schedule.
// Report grant-to-receipt separately from ready-to-receipt delay.
func runShared(t *testing.T, seconds int, quantum time.Duration, mode policy) homeResult {
	c, err := q.HomeCampaign("plus", 1, time.Duration(seconds)*time.Second, 40*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	cfg := conductor.Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: homeTarget}
	t.Logf("HOME policy=%s", mode)
	return simulate(t, c, cfg, quantum, mode).check(t)
}

func simulate(t *testing.T, c q.Campaign, cfg conductor.Config, quantum time.Duration, mode policy) *bidirectional {
	var err error
	if cfg.Accounts != c.Scenario.Accounts || cfg.Accounts > 8 {
		t.Fatal("unexpected fixed grants")
	}
	b := bidirectional{
		quantum:  quantum,
		paced:    mode == pacedBudget || mode == responsive,
		fixed:    mode == fixedDepth,
		campaign: c,
		stats:    make([][2]segmentStats, len(c.Workloads)),
		bySecond: make([][2]uint64, c.Scenario.Duration/time.Second),
		sinks:    new([2][]q.Arrival),
	}
	for i, phases := range [][]q.LinkPhase{c.Scenario.Phases, c.PeerPhases} {
		s := c.Scenario
		s.Phases = phases
		b.links[i], err = q.NewVirtualLink(s)
		if err != nil {
			t.Fatal(err)
		}
	}
	create := conductor.NewFlight
	if mode == responsive {
		create = conductor.NewResponsiveFlight
	}
	b.owner, err = create(1, 0, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range c.Workloads {
		for b.now = w.At; b.now < w.Until; b.now += quantum {
			for b.phase+1 < len(c.Scenario.Phases) && b.now >= c.Scenario.Phases[b.phase+1].At {
				b.phase++
			}
			b.advance(t)
			if !b.fixed && b.now > 0 && b.now%conductor.MinTick == 0 {
				if _, err := b.owner.Tick(1, b.now); err != nil {
					t.Fatal(err)
				}
			}
			b.offer(t, i, estimate.Upload, w, w.Up)
			b.offer(t, i, estimate.Download, w, w.Down)
		}
	}
	if len(b.events) != 0 {
		t.Fatal("unsettled final events", len(b.events))
	}
	return &b
}

func (b *bidirectional) verifyTimeline(t *testing.T) {
	t.Helper()
	if b.sinks == nil {
		t.Fatal("missing receiver timeline")
	}
	check := make([][2]uint64, len(b.bySecond))
	for d, series := range b.sinks {
		for _, a := range series {
			check[a.At/time.Second][d] += a.Bytes
		}
	}
	for i, v := range b.bySecond {
		if check[i] != v {
			t.Fatal("receiver counters disagree", i)
		}
	}
}

func (b *bidirectional) check(t *testing.T) homeResult {
	b.verifyTimeline(t)
	c := b.campaign
	result := homeResult{worst10: ^uint64(0), aligned10: ^uint64(0)}
	var all, observers, queued []time.Duration
	for i, w := range c.Workloads {
		for d, o := range []q.Offer{w.Up, w.Down} {
			s := b.stats[i][d]
			length := int((w.Until - w.At) / time.Second)
			if s.received != s.offered || (!o.Saturated && s.received != o.OfferedBPS*uint64(length)/8) {
				t.Fatalf("phase %d direction %d offered=%d delivered=%d", i, d, s.offered, s.received)
			}
			dist, err := q.RTT(s.samples)
			if err != nil || dist.Count != length*4 || (b.paced && dist.Max > homeTarget) {
				t.Errorf("phase %d direction %d observer: %+v %v", i, d, dist, err)
			}
			observers = append(observers, s.samples...)
			start, end := int(w.At/time.Second), int(w.Until/time.Second)
			if w.Kind == "idle" && b.bySecond[end-1][d] != 0 {
				t.Error("idle interval did not drain", i, d)
			}
			if o.Saturated {
				var total uint64
				for _, sec := range b.bySecond[start:end] {
					total += sec[d]
				}
				worst := total
				for j := start + 5; j+10 <= end; j++ {
					var n uint64
					for _, sec := range b.bySecond[j : j+10] {
						n += sec[d]
					}
					worst = min(worst, n)
				}
				when, exact, err := q.MinimumWindow(w.At+5*time.Second, w.Until, 10*time.Second, b.sinks[d])
				if err != nil || exact > worst {
					t.Fatal("invalid rolling service", when, exact, worst, err)
				}
				result.worst10 = min(result.worst10, exact)
				result.aligned10 = min(result.aligned10, worst)
				t.Logf("BULK paced=%t phase=%d dir=%d mean=%.3f worst10=%.3f aligned_bytes=%d window_bytes=%d window_ns=%d", b.paced, i, d, float64(total)*8/float64(length)/1e6, float64(exact)*8/1e7, worst, exact, (when - w.At).Nanoseconds())
				if total*8 < 150_000_000*uint64(length) || exact*8 < 150_000_000*10 {
					t.Error("bulk service below practical target", i, d)
				}
			}
			t.Logf("OBSERVER paced=%t phase=%d kind=%s dir=%d bps=%d streams=%d rtt=%+v samples=%v", b.paced, i, w.Kind, d, o.OfferedBPS, o.Streams, dist, s.samples)
			if o.Streams == 0 {
				continue
			}
			data, err := q.RTT(s.data)
			if err != nil || data.Count != s.attempts || len(s.queued) != s.attempts {
				t.Fatal("missing receipt", i, d, err)
			}
			inclusive, err := q.RTT(s.queued)
			if err != nil || (b.paced && inclusive.Max > homeTarget) {
				t.Errorf("phase %d direction %d queued: %+v %v", i, d, inclusive, err)
			}
			t.Logf("SERVICE paced=%t phase=%d kind=%s dir=%d rtt=%+v queued=%+v", b.paced, i, w.Kind, d, data, inclusive)
			all = append(all, s.data...)
			queued = append(queued, s.queued...)
		}
	}
	for d, paths := range b.perPath {
		for path, v := range paths {
			dist, err := q.RTT(v)
			if err != nil || b.outstanding[d][path] != 0 || (b.paced && dist.Max > homeTarget) {
				t.Errorf("path %d/%d: %+v %v", d, path, dist, err)
			}
			t.Logf("DATA paced=%t dir=%d account=%d verified=%+v", b.paced, d, path+1, dist)
		}
	}
	result.peak = b.report(t, "ALL", all).Max
	result.observer = b.report(t, "PROBES", observers).Max
	result.queued = b.report(t, "QUEUED", queued)
	return result
}

func (b *bidirectional) report(t *testing.T, name string, samples []time.Duration) q.Distribution {
	t.Helper()
	dist, err := q.RTT(samples)
	if err != nil {
		t.Fatal(err)
	}
	var late int
	for _, v := range samples {
		if v > homeTarget {
			late++
		}
	}
	t.Logf("%s paced=%t late=%d lost=0 rtt=%+v", name, b.paced, late, dist)
	return dist
}
