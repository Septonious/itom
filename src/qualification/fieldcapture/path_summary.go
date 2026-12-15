package main

// Count only completed adaptive rounds. These are sample counts, distinct
// from median targets. Offer, timeout and missing counts remain in the report.
type adaptiveCounts struct {
	Returned, Below150MS, At150MS, Over500MS int
}

func (c *adaptiveCounts) observe(us int64) {
	c.Returned++
	switch {
	case us < 150_000:
		c.Below150MS++
	case us == 150_000:
		c.At150MS++
	case us > 500_000:
		c.Over500MS++
	}
}

// A request and its reply need not use the same physical account.
// RoundTrip always measures both legs. Only the bounded comparisons
// below attribute individual outliers to a direction.
type pathRounds struct {
	Adaptive                                                               adaptiveCounts
	RoundTrip                                                              distribution
	OutboundDominantOver500MS, ReturnDominantOver500MS, AmbiguousOver500MS int
}

type controlPath struct {
	pathRounds
	PhoneAppend, ServerFetch, NonemptyServerFetch distribution
}

type returnPath struct {
	pathRounds
	ServerAppend, PhoneFetch, NonemptyPhoneFetch distribution
}

type pathSamples struct {
	rounds                             pathRounds
	elapsed, appendUS, fetch, nonempty []int64
}

func (s *pathSamples) observe(b probeBounds, half int64) {
	s.rounds.Adaptive.observe(b.RTTUS)
	s.elapsed = append(s.elapsed, b.RTTUS)
	if b.RTTUS <= 500_000 {
		return
	}
	switch {
	case b.OutboundLowerUS > half:
		s.rounds.OutboundDominantOver500MS++
	case b.ReturnLowerUS > half:
		s.rounds.ReturnDominantOver500MS++
	default:
		s.rounds.AmbiguousOver500MS++
	}
}

// Keep only paired durations from a validated adaptive exchange. Subtract
// within each exchange before sorting. The remainder includes queues and
// primary setup. It is not a one-way delay or a predicted Direct RTT.
type adaptiveLeg struct {
	start, challenge, outside int64
}

func (r report) addRelayTiming(samples map[string][]int64, start, end int64) {
	for _, leg := range r.adaptiveLegs {
		if end != 0 && (leg.start < start || leg.start >= end) {
			continue
		}
		samples["adaptive_challenge"] = append(samples["adaptive_challenge"], leg.challenge)
		samples["adaptive_outside_challenge"] = append(samples["adaptive_outside_challenge"], leg.outside)
	}
}

func (r *report) describeControlPaths(p pair, tokens map[uint64]map[string]probe) {
	if r.Matched == 0 || r.ServerMinusPhoneLowerUS > r.ServerMinusPhoneUpperUS {
		return
	}
	// Index 0 receives at the phone and 1 at the primary. Keep samples
	// only for slots with a causal, matched, adaptive round.
	var paths [2][21]pathSamples
	for _, events := range tokens {
		start, end := events["admitted"], events["returned"]
		if start.Kind == "" || end.Kind == "" || start.Slot != 0 {
			continue
		}
		b, ok := r.roundBounds(events)
		if !ok {
			continue
		}
		challenge := events["reply"].AtUS - events["challenge"].AtUS
		if challenge <= b.RTTUS {
			r.adaptiveLegs = append(r.adaptiveLegs, adaptiveLeg{start.AtUS, challenge, b.RTTUS - challenge})
		}
		for side, slot := range [2]int{b.ReturnedSlot, b.ReceivedSlot} {
			if slot > 0 && slot <= 20 {
				paths[side][slot].observe(b, (end.AtUS-start.AtUS)/2)
			}
		}
	}
	for side, windows := range p {
		for _, w := range windows {
			for _, cmd := range w.Commands {
				slot := int(cmd[2])
				if slot < 1 || slot > 20 || cmd[4] < 0 {
					continue
				}
				if cmd[3] == 3 {
					s := &paths[1-side][slot]
					if len(s.elapsed) > 0 {
						s.appendUS = append(s.appendUS, cmd[1])
					}
				}
				s := &paths[side][slot]
				if cmd[3] != 1 || len(s.elapsed) == 0 {
					continue
				}
				s.fetch = append(s.fetch, cmd[1])
				if cmd[4] > 0 {
					s.nonempty = append(s.nonempty, cmd[1])
				}
			}
		}
	}
	r.ControlPaths = make(map[int]controlPath)
	r.ReturnPaths = make(map[int]returnPath)
	for side := range paths {
		for slot, s := range paths[side] {
			if len(s.elapsed) == 0 {
				continue
			}
			s.rounds.RoundTrip = summarize(s.elapsed)
			writer, reader, nonempty := summarize(s.appendUS), summarize(s.fetch), summarize(s.nonempty)
			if side == 0 {
				r.ReturnPaths[slot] = returnPath{s.rounds, writer, reader, nonempty}
			} else {
				r.ControlPaths[slot] = controlPath{s.rounds, writer, reader, nonempty}
			}
		}
	}
}
