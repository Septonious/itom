package main

// These bounds cover the whole mail path including queueing and FETCH.
// They do not measure IP propagation. The monotonic origin offset must
// remain inside the intersection established by all matched exchanges.
type probeBounds struct {
	StartUS, RTTUS                   int64
	ReceivedSlot, ReturnedSlot       int
	OutboundLowerUS, OutboundUpperUS int64
	ReturnLowerUS, ReturnUpperUS     int64
}

type adaptiveTail struct {
	ThresholdMS, Matched, OutboundDominant, ReturnDominant, Ambiguous int
	Nearby                                                            nearbyCommands
	Worst                                                             *probeBounds `json:",omitempty"`
}

// Count individual outliers separately from the median acceptance test.
// Only attribute a direction if it took more than half of the round trip
// at every possible clock offset. A tie stays ambiguous.
func (r report) adaptiveOutliers(p pair, tokens map[uint64]map[string]probe) *adaptiveTail {
	lo, hi := r.ServerMinusPhoneLowerUS, r.ServerMinusPhoneUpperUS
	if r.Matched == 0 || lo > hi {
		return nil
	}
	tail := &adaptiveTail{ThresholdMS: 400}
	var slow *slowCommands
	for _, events := range tokens {
		start, end := events["admitted"], events["returned"]
		if start.Kind == "" || start.Slot != 0 || end.ElapsedUS <= int64(tail.ThresholdMS)*1000 {
			continue
		}
		b, ok := r.roundBounds(events)
		if !ok {
			continue
		}
		span := end.AtUS - start.AtUS
		tail.Matched++
		if slow == nil {
			slow = indexSlowCommands(p)
		}
		switch {
		case b.OutboundLowerUS > span/2:
			tail.OutboundDominant++
			tail.Nearby.observe(slow, 1, start, events["received"])
		case b.ReturnLowerUS > span/2:
			tail.ReturnDominant++
			tail.Nearby.observe(slow, 0, events["queued"], end)
		default:
			tail.Ambiguous++
		}
		if w := tail.Worst; w == nil || b.RTTUS > w.RTTUS || (b.RTTUS == w.RTTUS && b.StartUS < w.StartUS) {
			tail.Worst = &b
		}
	}
	return tail
}

func matchedRelay(t map[string]probe) (probe, probe, bool) {
	recv, challenge, reply := t["received"], t["challenge"], t["reply"]
	return recv, reply, recv.Kind != "" && challenge.Kind != "" && reply.Kind != "" &&
		recv.AtUS <= challenge.AtUS && challenge.AtUS <= reply.AtUS
}

func (r report) roundBounds(events map[string]probe) (probeBounds, bool) {
	lo, hi := r.ServerMinusPhoneLowerUS, r.ServerMinusPhoneUpperUS
	start, end := events["admitted"], events["returned"]
	recv, reply, ok := matchedRelay(events)
	if !ok {
		return probeBounds{}, false
	}
	// Elapsed duration and both event instants truncate to microseconds
	// independently. Reject larger discrepancies in the local clock.
	span := end.AtUS - start.AtUS
	if span < end.ElapsedUS || span > end.ElapsedUS+1 {
		return probeBounds{}, false
	}
	out, back := recv.AtUS-start.AtUS, end.AtUS-reply.AtUS
	return probeBounds{StartUS: start.AtUS, RTTUS: end.ElapsedUS,
		ReceivedSlot: recv.Slot, ReturnedSlot: end.Slot,
		OutboundLowerUS: out - hi, OutboundUpperUS: out - lo,
		ReturnLowerUS: back + lo, ReturnUpperUS: back + hi}, true
}
