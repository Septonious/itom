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
	byPhase := phases(p[0], [8]int64{0, 1000000, 1000000, 4100000, 4100000, 6000000, 6000000, 7000000})
	if byPhase["download"].Adaptive != (adaptiveCounts{4, 0, 1, 2}) || byPhase["upload"].Adaptive.Returned != 0 {
		t.Fatal(byPhase)
	}
}
