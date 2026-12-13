package conductor_test

import (
	"fmt"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

// Retain one entry per admitted command only in the independent test.
// Reconstruct original application write boundaries even for partial tails.
type lightCommand struct {
	offset, bytes  uint64
	started, ended time.Duration
	lost           bool
}

type lightStream struct {
	width    int
	commands [2][]lightCommand
	age      [2]pendingTime
}

func (l *lightStream) begin(t *testing.T, f *conductor.Flight, d estimate.Direction, s *segmentStats, w q.Workload, first, pending uint64, now time.Duration) (conductor.Ticket, uint64, time.Duration, error) {
	if w.Up.Streams != 1 || l.width < 1 || l.width > conductor.MaxStreamWrites || len(l.commands[d]) != s.attempts {
		t.Fatal("invalid stream")
	}
	slot := s.attempts % profileSize
	var k conductor.Ticket
	var retry time.Duration
	var err error
	n := first
	if l.width == 1 {
		k, retry, err = f.BeginAvailable(1, d, slot, n, now)
	} else {
		var lengths [conductor.MaxStreamWrites]uint64
		count := 0
		for count < l.width && pending > 0 {
			if pending < w.UnitBytes && now+time.Millisecond < w.Until {
				break
			}
			lengths[count] = min(w.UnitBytes, pending)
			pending -= lengths[count]
			count++
		}
		g, r, e := f.BeginStream(1, d, slot, lengths[:count], now)
		k, n, retry, err = g.Ticket, g.Bytes, r, e
		if err == nil && (g.Writes < 1 || g.Writes > count || n != (uint64(g.Writes)-1)*w.UnitBytes+lengths[g.Writes-1]) {
			t.Fatal("invalid stream grant")
		}
	}
	if err == nil {
		l.commands[d] = append(l.commands[d], lightCommand{offset: s.offered, bytes: n, started: now})
	}
	return k, n, retry, err
}

func (l *lightStream) finish(t *testing.T, e exchange, now time.Duration) {
	cmd := &l.commands[e.dir][e.index]
	if cmd.bytes != e.n || cmd.started != e.started || cmd.ended != 0 || now <= cmd.started {
		t.Fatal("duplicate or stale light result")
	}
	cmd.ended, cmd.lost = now, e.dropped
}

// A bulk source is always ready while saturated. Account for every
// interval including initial blocking and the final unadmitted head.
// This view does not depend on how many requests managed to start.
type pendingTime struct {
	span, over, longest time.Duration
	collapse            int
}

func (p *pendingTime) record(ready, at time.Duration) {
	wait := at - ready
	p.span += wait
	p.over += max(0, wait-probeDeadline)
	p.longest = max(p.longest, wait)
	if at >= 20*time.Second && at < 28*time.Second {
		p.collapse++
	}
}

type streamSummary struct {
	age                                            pendingTime
	light, bulk                                    []time.Duration
	attempted, lost, commands, bulkCount, bulkLost int
	windowBytes, useful, tail                      uint64
}

func (s *streamSummary) record(t *testing.T, b *bidirectional, l *lightStream, d int) {
	w, light, bulk := b.campaign.Workloads[1], b.stats[1][d], b.stats[2][d]
	offset, confirmed := uint64(0), uint64(0)
	before := s.attempted
	for _, cmd := range l.commands[d] {
		if cmd.offset != offset || cmd.ended == 0 || cmd.bytes == 0 || cmd.bytes > cellUnit ||
			(cmd.bytes%w.UnitBytes != 0 && offset+cmd.bytes != light.offered) {
			t.Fatal("invalid command range")
		}
		end := offset + cmd.bytes
		s.commands++
		for offset < end {
			offset += min(w.UnitBytes, end-offset)
			// Independent release clock. Bytes for this tick are available
			// on its left edge, matching the original paced source.
			ready := w.At + time.Duration((offset*8000-1)/w.Up.OfferedBPS)*time.Millisecond
			if cmd.started < ready {
				t.Fatal("read ahead of application")
			}
			s.attempted++
			if cmd.lost {
				s.lost++
			} else {
				s.light = append(s.light, cmd.ended-ready)
			}
		}
		if !cmd.lost {
			confirmed += cmd.bytes
		}
	}
	if offset != light.offered || confirmed != light.confirmed || uint64(s.attempted-before) != (offset+w.UnitBytes-1)/w.UnitBytes ||
		len(l.commands[d]) != light.attempts || light.offered != light.received+light.missing || light.received != light.confirmed+light.unconfirmed {
		t.Fatal("light writes do not reconcile")
	}
	w = b.campaign.Workloads[2]
	age := l.age[d]
	for i := range w.Up.Streams {
		age.record(max(w.At, bulk.next[i]), w.Until)
	}
	if age.span != time.Duration(w.Up.Streams)*(w.Until-w.At) {
		t.Fatal("uncovered source time")
	}
	s.age.span += age.span
	s.age.over += age.over
	s.age.longest = max(s.age.longest, age.longest)
	s.age.collapse += age.collapse
	s.windowBytes += light.inWindow
	s.bulk = append(s.bulk, bulk.queued...)
	s.bulkCount += bulk.attempts
	s.bulkLost += bulk.lostData + bulk.lostReceipt
	s.useful += bulk.inWindow
	s.tail += bulk.tail
}

func (s *streamSummary) report(t *testing.T, d int) {
	t.Helper()
	t.Logf("PENDING dir=%d span_ms=%d over_ms=%d longest_ms=%d collapse=%d", d, s.age.span.Milliseconds(), s.age.over.Milliseconds(), s.age.longest.Milliseconds(), s.age.collapse)
	for _, v := range []struct {
		name                      string
		times                     []time.Duration
		attempted, lost, commands int
		received, tail            uint64
	}{
		{"light", s.light, s.attempted, s.lost, s.commands, s.windowBytes, 0},
		{"bulk", s.bulk, s.bulkCount, s.bulkLost, s.bulkCount, s.useful, s.tail},
	} {
		dist, err := q.RTT(v.times)
		if err != nil || dist.Count+v.lost != v.attempted {
			t.Fatal("incomplete series", err)
		}
		late, over200 := 0, 0
		for _, x := range v.times {
			if x > probeDeadline {
				late++
			}
			if x > homeTarget {
				over200++
			}
		}
		t.Logf("STREAM dir=%d phase=%s attempted=%d lost=%d late=%d over200=%d commands=%d received=%d tail=%d rtt=%+v", d, v.name, v.attempted, v.lost, late, over200, v.commands, v.received, v.tail, dist)
	}
}

func TestCellStream(t *testing.T) {
	runStreams(t, []int{60, 100, 120, 160, 200}, []int{1, 2, 4, 8, 16}, 500000, 4001, 4008)
}

func TestCellStreamValidation(t *testing.T) {
	for _, rate := range []uint64{100000, 330000, 850000} {
		runStreams(t, []int{85, 115, 185}, []int{1, 8}, rate, 8001, 8016)
	}
}

func runStreams(t *testing.T, commands, widths []int, bps uint64, first, last int64) {
	for _, ms := range commands {
		for _, k := range []int{4, 8} {
			for _, width := range widths {
				t.Run(fmt.Sprintf("bps%d/cmd%d/start%d/width%d", bps, ms, k, width), func(t *testing.T) {
					var summary [2]streamSummary
					for seed := first; seed <= last; seed++ {
						c, err := q.VariableCellularCampaign("plus", seed)
						if err != nil {
							t.Fatal(err)
						}
						c.Workloads[1].Up.OfferedBPS = bps
						c.Workloads[1].Down.OfferedBPS = bps
						if err := c.Validate(); err != nil {
							t.Fatal(err)
						}
						l := lightStream{width: width}
						a := cellGrantTrial{initial: k, command: time.Duration(ms) * time.Millisecond, light: &l}
						b, g := a.run(t, c, new(cellBands))
						if g.opens != k || g.joins != 0 || g.socketTicks != k*4*160 {
							t.Fatal("fixed grant changed")
						}
						for d := range summary {
							summary[d].record(t, b, &l, d)
						}
					}
					for d := range summary {
						summary[d].report(t, d)
					}
				})
			}
		}
	}
}

func TestStreamSourceTime(t *testing.T) {
	var age pendingTime
	age.record(19*time.Second, 20*time.Second)
	age.record(20*time.Second, 20*time.Second+probeDeadline)
	age.record(20*time.Second+probeDeadline, 28*time.Second)
	if age.span != 9*time.Second || age.over != 6750*time.Millisecond || age.longest != 7250*time.Millisecond || age.collapse != 2 {
		t.Fatal(age)
	}
}
