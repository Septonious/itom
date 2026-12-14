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

// Group by the physical slot that actually received a round. A return may
// use another account. Do not assign an outbound cause solely from the RTT.
type controlPath struct {
	Adaptive                                                               adaptiveCounts
	RoundTrip, ServerFetch, NonemptyServerFetch                            distribution
	OutboundDominantOver500MS, ReturnDominantOver500MS, AmbiguousOver500MS int
}

func (r report) controlPaths(primary stream, tokens map[uint64]map[string]probe) map[int]controlPath {
	lo, hi := r.ServerMinusPhoneLowerUS, r.ServerMinusPhoneUpperUS
	if r.Matched == 0 || lo > hi {
		return nil
	}
	var rounds, fetch, nonempty [21][]int64
	paths := make(map[int]controlPath)
	for _, events := range tokens {
		start, end := events["admitted"], events["returned"]
		if start.Kind == "" || end.Kind == "" || start.Slot != 0 {
			continue
		}
		b, ok := r.roundBounds(events)
		if !ok || b.ReceivedSlot < 1 || b.ReceivedSlot > 20 {
			continue
		}
		slot := b.ReceivedSlot
		p := paths[slot]
		p.Adaptive.observe(b.RTTUS)
		rounds[slot] = append(rounds[slot], b.RTTUS)
		if b.RTTUS > 500_000 {
			half := (end.AtUS - start.AtUS) / 2
			switch {
			case b.OutboundLowerUS > half:
				p.OutboundDominantOver500MS++
			case b.ReturnLowerUS > half:
				p.ReturnDominantOver500MS++
			default:
				p.AmbiguousOver500MS++
			}
		}
		paths[slot] = p
	}
	for _, w := range primary {
		for _, cmd := range w.Commands {
			slot := int(cmd[2])
			if _, measured := paths[slot]; !measured || cmd[3] != 1 || cmd[4] < 0 {
				continue
			}
			fetch[slot] = append(fetch[slot], cmd[1])
			if cmd[4] > 0 {
				nonempty[slot] = append(nonempty[slot], cmd[1])
			}
		}
	}
	for slot, p := range paths {
		p.RoundTrip = summarize(rounds[slot])
		p.ServerFetch = summarize(fetch[slot])
		p.NonemptyServerFetch = summarize(nonempty[slot])
		paths[slot] = p
	}
	return paths
}
