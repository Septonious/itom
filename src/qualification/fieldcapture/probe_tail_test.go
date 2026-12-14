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
