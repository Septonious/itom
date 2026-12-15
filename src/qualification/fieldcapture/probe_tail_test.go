package main

import "testing"

func TestAdaptiveTailUsesCausalBounds(t *testing.T) {
	// Server's clock is ahead by 1 second, unknown to the importer.
	p := pair{stream{&window{}}, stream{&window{}}}
	add := func(id uint64, sent, outbound, back int64, pinned int) {
		received := sent + 1_000_000 + outbound
		span := outbound + back + 1_000
		p[0][0].Probes = append(p[0][0].Probes,
			probe{Kind: "admitted", Token: id, AtUS: sent, Slot: pinned},
			probe{Kind: "returned", Token: id, AtUS: sent + span, ElapsedUS: span, Slot: 4})
		p[1][0].Probes = append(p[1][0].Probes,
			probe{Kind: "received", Token: id, AtUS: received, Slot: 7},
			probe{Kind: "challenge", Token: id, AtUS: received + 500},
			probe{Kind: "reply", Token: id, AtUS: received + 1_000})
	}
	add(1, 0, 50_000, 50_000, 0) // clock interval 950,000..1,050,000
	add(2, 1_000_000, 100_000, 600_000, 0)
	add(3, 2_000_000, 450_000, 100_000, 0)
	add(4, 3_000_000, 250_000, 240_000, 0)
	add(5, 4_000_000, 100_000, 299_000, 0) // exactly 400 ms
	add(6, 5_000_000, 100_000, 900_000, 4) // pinned
	add(7, 7_000_000, 100_000, 900_000, 0)
	p[1][0].Probes = p[1][0].Probes[:len(p[1][0].Probes)-1] // missing reply
	r := analyze(p)
	a := r.AdaptiveTail
	if a == nil || a.Matched != 3 || a.OutboundDominant != 1 || a.ReturnDominant != 1 || a.Ambiguous != 1 {
		t.Fatalf("outlier classification %+v", a)
	}
	if b := a.Worst; b == nil || b.ReceivedSlot != 7 || b.ReturnedSlot != 4 || b.RTTUS != 701000 ||
		b.OutboundLowerUS != 50000 || b.OutboundUpperUS != 150000 || b.ReturnLowerUS != 550000 || b.ReturnUpperUS != 650000 {
		t.Fatalf("unexpected bounds %+v", b)
	}
	// A contradictory offset cannot support any directional inference.
	p[1][0].Probes[0].AtUS -= 200000
	if analyze(p).AdaptiveTail != nil {
		t.Fatal("inconsistent clock interval accepted")
	}
}

func TestControlPathsSeparateReturnsFromOutboundStalls(t *testing.T) {
	p := pair{stream{&window{}}, stream{&window{Commands: [][9]int64{
		{0, 5000, 3, 1, 0}, {0, 85000, 3, 1, 1}, {0, 999000, 3, 1, -1}, {0, 1, 3, 2, 1}, {0, 100, 4, 1, 0},
	}}}}
	for i, us := range []int64{140000, 150000, 500000, 500001, 600000, 700000, 800000} {
		token := uint64(i + 1)
		start := int64(i) * 1000000
		outbound := us - 70000
		if i == 4 {
			outbound = 70000
		}
		pin := 0
		if i == 5 {
			pin = 4
		}
		p[0][0].Probes = append(p[0][0].Probes, probe{Kind: "admitted", Slot: pin, Token: token, AtUS: start}, probe{Kind: "returned", Slot: 4, Token: token, AtUS: start + us, ElapsedUS: us})
		if i == 6 {
			continue
		}
		at := start + outbound
		for _, kind := range []string{"received", "challenge", "reply"} {
			p[1][0].Probes = append(p[1][0].Probes, probe{Kind: kind, Slot: 3, Token: token, AtUS: at})
		}
	}
	p[0][0].Commands = [][9]int64{{0, 51000, 3, 3, 1}, {0, 9000, 4, 1, 0}, {0, 170000, 4, 1, 1}, {0, 999000, 4, 1, -1}}
	p[1][0].Commands = append(p[1][0].Commands, [9]int64{0, 49000, 4, 3, 1}, [9]int64{0, 999000, 4, 3, -1})
	r := analyze(p)
	a := r.ControlPaths[3]
	b := r.ReturnPaths[4]
	if len(r.ReturnPaths) != 1 || a.pathRounds != b.pathRounds || a.PhoneAppend.MedianMS != 51 || b.ServerAppend.MedianMS != 49 || b.PhoneFetch.N != 2 || b.NonemptyPhoneFetch.MedianMS != 170 {
		t.Fatal("direction or failed command mixed into results", a, b)
	}
	if r.Adaptive != (adaptiveCounts{6, 1, 1, 3}) || len(r.ControlPaths) != 1 || a.Adaptive != (adaptiveCounts{5, 1, 1, 2}) || a.RoundTrip.N != 5 || a.OutboundDominantOver500MS != 1 || a.ReturnDominantOver500MS != 1 || a.ServerFetch.N != 2 || a.NonemptyServerFetch.MedianMS != 85 {
		t.Fatal(r.Adaptive, r.ControlPaths)
	}
	byPhase := r.phases(p[0], [8]int64{0, 1000000, 1000000, 4100000, 4100000, 6000000, 6000000, 7000000})
	if byPhase["download"].Adaptive != (adaptiveCounts{4, 0, 1, 2}) || byPhase["upload"].Adaptive.Returned != 0 {
		t.Fatal(byPhase)
	}
}

func TestAdaptiveChallengeUsesMatchedDurations(t *testing.T) {
	p := pair{stream{&window{}}, stream{&window{}}}
	// The primary has an unrelated monotonic origin. The third idle
	// offer returns during download. The fourth is a pinned probe.
	for i, row := range [][2]int64{{100, 10}, {180, 90}, {210, 20}, {800, 28}, {200, 21}, {500, 7}} {
		tok := uint64(i + 1)
		sent, elapsed, relay := int64(i)*1_000_000, row[0]*1000, row[1]*1000
		slot := 0
		if i == 3 {
			slot = 2
		}
		p[0][0].Probes = append(p[0][0].Probes,
			probe{Kind: "admitted", Token: tok, AtUS: sent, Slot: slot},
			probe{Kind: "returned", Token: tok, AtUS: sent + elapsed, ElapsedUS: elapsed})
		if i == 5 {
			continue // unpaired, still counts toward raw RTT
		}
		at := sent + 8_000_000 + 40_000
		p[1][0].Probes = append(p[1][0].Probes,
			probe{Kind: "received", Token: tok, AtUS: at - 1000},
			probe{Kind: "challenge", Token: tok, AtUS: at},
			probe{Kind: "reply", Token: tok, AtUS: at + relay})
	}
	r := analyze(p)
	ph := r.phases(p[0], [8]int64{0, 2_100_000, 2_100_000, 6_000_000, 6_000_000, 7_000_000, 7_000_000, 8_000_000})
	idle, down := ph["idle"].RTT, ph["download"].RTT
	// median(100-10,180-90,210-20) = 90, while 180-20 = 160.
	if idle["adaptive_outside_challenge"].MedianMS != 90 || idle["adaptive_challenge"].MedianMS != 20 ||
		idle["adaptive"].MedianMS != 180 || down["adaptive_outside_challenge"].MedianMS != 179 ||
		down["adaptive_challenge"].N != 1 || r.RTT["adaptive"].N != 5 || r.RTT["adaptive_challenge"].N != 4 {
		t.Fatalf("mismatched durations %+v %+v %+v", r.RTT, idle, down)
	}
}

func TestNearbyCommandsStayOnTheObservedLeg(t *testing.T) {
	// Write admission at 2 s phone time. Primary first rows at
	// 11 and 12 s. Both clocks are local to the recording device.
	p := pair{stream{&window{Commands: [][9]int64{
		{2_220_000, 63_000, 6, 3, 1, 0, 0, 0, 215_000},
		{2_210_000, 63_000, 6, 3, 1, 0, 0, 0, 210_000},
		{2_220_000, 63_000, 5, 3, -1, 0, 0, 0, 220_000},
	}}}, stream{&window{Commands: [][9]int64{
		{11_100_000, 901_000, 6, 1, 1, 0, 900_000},
		{10_360_000, 640_000, 6, 1, 1, 0, 640_000},
		{10_360_000, 640_000, 5, 1, 0, 0, 0},
		{10_360_000, 640_000, 5, 1, 2, 0, 10_000},
	}}}}
	idx := indexSlowCommands(p)
	sent := probe{Kind: "admitted", AtUS: 2_000_000}
	var n nearbyCommands
	n.observe(idx, 1, sent, probe{Slot: 6, AtUS: 11_125_000})
	n.observe(idx, 1, sent, probe{Slot: 5, AtUS: 11_125_000})
	n.observe(idx, 0, sent, probe{Slot: 6, AtUS: 11_125_000})
	n.observe(idx, 1, probe{}, probe{Slot: 6, AtUS: 11_125_001})
	n.observe(idx, 1, probe{}, probe{Slot: 6, AtUS: 12_000_000})
	n.observe(idx, 1, sent, probe{})
	if n != (nearbyCommands{ReaderChecks: 5, SlowFirstRow: 2, WriterChecks: 3, LongQueue: 1, Both: 1}) {
		t.Fatalf("wrong leg or duplicate %+v", n)
	}
}
