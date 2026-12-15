package main

import (
	"fmt"
	"math/bits"
	"slices"
)

type distribution struct {
	N                             int
	MinMS, MedianMS, P95MS, MaxMS float64
}

func summarize(x []int64) distribution {
	n := len(x)
	if n == 0 {
		return distribution{}
	}
	slices.Sort(x)
	return distribution{n, float64(x[0]) / 1000, float64(x[(n-1)/2]+x[n/2]) / 2000, float64(x[(95*n-1)/100]) / 1000, float64(x[n-1]) / 1000}
}

type summary struct {
	GrantSamples, Ceiling, PeakCommitted, PeakUnion, PeakEligible int
	Windows, MissingDelivery, MaxGapUS, Commands, FailedCommands  int
	FirstUS, LastUS                                               int64
	DroppedCommands, DroppedProbes                                uint64
	Timing                                                        map[string]distribution
	// Per-second increments in the sender's authenticated delivery counter.
	// A missing second has no complete observation.
	DeliveredBytes map[int64]uint64
}

func describe(rows stream) summary {
	first, last := rows[0], rows[len(rows)-1]
	r := summary{Windows: len(rows), FirstUS: first.ElapsedUS, LastUS: last.ElapsedUS, DroppedCommands: last.CommandDrops, DroppedProbes: last.ProbeDrops, Timing: dataQueueTiming(rows), DeliveredBytes: map[int64]uint64{}}
	var prev *window
	ops := [8]string{"", "control_fetch", "data_fetch", "control_append", "data_append", "data_audit", "idle_notify", "idle_timer"}
	samples := map[string][]int64{}
	for i, w := range rows {
		if i > 0 {
			r.MaxGapUS = max(r.MaxGapUS, int(w.ElapsedUS-rows[i-1].ElapsedUS))
		}
		if g := w.Grant; g != nil {
			r.GrantSamples++
			r.Ceiling = max(r.Ceiling, g.Ceiling)
			r.PeakCommitted = max(r.PeakCommitted, g.Committed)
			r.PeakUnion = max(r.PeakUnion, g.PeakUnion)
		}
		for _, e := range w.Probes {
			if e.Kind == "sweep" {
				r.PeakEligible = max(r.PeakEligible, bits.OnesCount32(e.Eligible))
			}
		}
		if w.Delivery == nil {
			r.MissingDelivery++
		} else {
			if prev != nil && w.Delivery.Delivered >= prev.Delivery.Delivered {
				r.DeliveredBytes[w.ElapsedUS/1e6] += w.Delivery.Delivered - prev.Delivery.Delivered
			}
			prev = w
		}
		for _, c := range w.Commands {
			r.Commands++
			if c[4] < 0 {
				r.FailedCommands++
				continue
			}
			name := ops[c[3]]
			if c[3] == 1 && c[4] == 0 {
				name = "empty_fetch"
			}
			samples[name] = append(samples[name], c[1])
			if (c[3] == 3 || c[3] == 4) && c[8] >= 0 {
				samples[name+"_queue"] = append(samples[name+"_queue"], c[8])
			}
		}
	}
	for k, v := range samples {
		r.Timing[k] = summarize(v)
	}
	return r
}

type report struct {
	StallStress                                       bool `json:",omitempty"`
	DataStress                                        bool `json:",omitempty"`
	ReaderStress                                      bool `json:",omitempty"`
	Adaptive                                          adaptiveCounts
	ControlPaths                                      map[int]controlPath `json:",omitempty"`
	ReturnPaths                                       map[int]returnPath  `json:",omitempty"`
	AdaptiveTail                                      *adaptiveTail       `json:",omitempty"`
	Phases                                            map[string]phase    `json:",omitempty"`
	Phone, Server                                     summary
	Admitted, Timeouts, Late, WithoutOutcome, Matched int
	Declined                                          map[string]int
	RTT                                               map[string]distribution
	ServerMinusPhoneLowerUS, ServerMinusPhoneUpperUS  int64
	Slots                                             []int
	adaptiveLegs                                      []adaptiveLeg
}

func analyze(p pair) report {
	r := report{Phone: describe(p[0]), Server: describe(p[1]), Declined: map[string]int{}, RTT: map[string]distribution{}}
	samples := map[string][]int64{}
	tokens := map[uint64]map[string]probe{}
	var masks uint32
	for side, rows := range p {
		for _, w := range rows {
			for _, e := range w.Probes {
				if side == 0 {
					switch e.Kind {
					case "declined":
						r.Declined[e.Reason]++
						continue
					case "sweep":
						if bits.OnesCount32(e.Eligible) >= 8 {
							masks |= e.Eligible
						}
						continue
					case "admitted":
						r.Admitted++
					case "timeout":
						r.Timeouts++
					case "late":
						r.Late++
					case "returned":
					default:
						continue
					}
				} else if e.Kind != "received" && e.Kind != "challenge" && e.Kind != "reply" && e.Kind != "queued" {
					continue
				}
				if e.Token == 0 {
					continue
				}
				if tokens[e.Token] == nil {
					tokens[e.Token] = map[string]probe{}
				}
				tokens[e.Token][e.Kind] = e
			}
		}
	}
	for i := 1; i <= 20; i++ {
		if masks&(1<<(i-1)) != 0 {
			r.Slots = append(r.Slots, i)
		}
	}
	for _, t := range tokens {
		start, ok := t["admitted"]
		if !ok {
			continue
		}
		end, ok := t["returned"]
		if !ok {
			if t["timeout"].Kind == "" && t["late"].Kind == "" {
				r.WithoutOutcome++
			}
			continue
		}
		if start.Slot == 0 {
			r.Adaptive.observe(end.ElapsedUS)
		}
		key := pathName(start.Slot)
		samples[key] = append(samples[key], end.ElapsedUS)
		recv, reply, ok := matchedRelay(t)
		if !ok {
			continue
		}
		challenge := t["challenge"]
		// Only authenticated causal ordering bounds the difference between two
		// monotonic origins. Neither wall clocks nor symmetric paths are assumed.
		low, high := reply.AtUS-end.AtUS, recv.AtUS-start.AtUS
		if r.Matched == 0 {
			r.ServerMinusPhoneLowerUS, r.ServerMinusPhoneUpperUS = low, high
		}
		r.ServerMinusPhoneLowerUS = max(r.ServerMinusPhoneLowerUS, low)
		r.ServerMinusPhoneUpperUS = min(r.ServerMinusPhoneUpperUS, high)
		r.Matched++
		samples["server_before_challenge"] = append(samples["server_before_challenge"], challenge.AtUS-recv.AtUS)
		samples["relay_challenge"] = append(samples["relay_challenge"], reply.AtUS-challenge.AtUS)
		samples["outside_relay_and_setup"] = append(samples["outside_relay_and_setup"], end.ElapsedUS-(reply.AtUS-recv.AtUS))
	}
	r.AdaptiveTail = r.adaptiveOutliers(p, tokens)
	r.describeControlPaths(p, tokens)
	r.addRelayTiming(samples, 0, 0)
	for k, v := range samples {
		r.RTT[k] = summarize(v)
	}
	return r
}

// Assign a reply to the phase where the offer began. A late reply in a
// different window cannot improve the next phase or disappear at the boundary.
type phase struct {
	Adaptive                                 adaptiveCounts
	Sender                                   *senderEvidence `json:",omitempty"`
	StartUS, EndUS                           int64
	Declined                                 map[string]int
	Admitted, Timeouts, Late, WithoutOutcome int
	RTT                                      map[string]distribution
}

func (rep report) phases(phone stream, times [8]int64) map[string]phase {
	results := make(map[uint64]probe)
	for _, w := range phone {
		for _, e := range w.Probes {
			switch e.Kind {
			case "timeout", "late", "returned":
				results[e.Token] = e
			}
		}
	}
	out := map[string]phase{}
	for i, name := range []string{"idle", "download", "upload", "recovery"} {
		a := phase{StartUS: times[i*2], EndUS: times[i*2+1], Declined: map[string]int{}, RTT: map[string]distribution{}}
		samples := map[string][]int64{}
		for _, w := range phone {
			for _, e := range w.Probes {
				if e.AtUS < a.StartUS || e.AtUS >= a.EndUS {
					continue
				}
				if e.Kind == "declined" {
					a.Declined[e.Reason]++
					continue
				}
				if e.Kind != "admitted" {
					continue
				}
				a.Admitted++
				r := results[e.Token]
				switch r.Kind {
				case "timeout":
					a.Timeouts++
				case "late":
					a.Late++
				case "returned":
					if e.Slot == 0 {
						a.Adaptive.observe(r.ElapsedUS)
					}
					k := pathName(e.Slot)
					samples[k] = append(samples[k], r.ElapsedUS)
				default:
					a.WithoutOutcome++
				}
			}
		}
		rep.addRelayTiming(samples, a.StartUS, a.EndUS)
		for k, x := range samples {
			a.RTT[k] = summarize(x)
		}
		out[name] = a
	}
	return out
}

func pathName(slot int) string {
	if slot == 0 {
		return "adaptive"
	}
	return fmt.Sprintf("pinned_%02d", slot)
}
