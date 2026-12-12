package qualification

import (
	"errors"
	"fmt"
	"math/bits"
	"time"
)

// OriginDelivery is independently verified sink payload attributed to the
// workload phase that generated it. Probe and protocol bytes are excluded.
// This is an offline evidence format, not a network protocol.
type OriginDelivery struct {
	Phase int
	Bytes uint64
}

type DirectionDemand struct {
	// Generated counts complete workload units released by the fixture source,
	// regardless of whether a candidate accepts them immediately.
	Generated uint64
	// ReadyThroughout is observed by the workload generator, not the engine.
	ReadyThroughout bool
	Delivered       []OriginDelivery
}

type DemandSample struct {
	Start    time.Duration
	Up, Down DirectionDemand
}

type DirectionBalance struct {
	Generated, Delivered, ByDeadline uint64
}
type DemandReport struct {
	// For every workload phase, preserve late deliveries in its origin balance.
	Up, Down []DirectionBalance
}

// finiteBudget rounds the cumulative offered bit budget down to whole units.
// The campaign's validated dimensions ensure the quotient fits uint64.
func finiteBudget(o Offer, unit uint64, elapsed time.Duration) uint64 {
	hi, lo := bits.Mul64(o.OfferedBPS, uint64(elapsed))
	n, _ := bits.Div64(hi, lo, 8*uint64(time.Second))
	return n / unit * unit
}

// InspectDemand checks independent source and sink observations against the
// complete declared workload. Unlike metric-only inspection, it cannot pass a
// missing finite offered workload or attribute its late bytes to a later bulk
// phase. It does not prove that the observations themselves were collected;
// that remains the responsibility of an independent local fixture runner.
func InspectDemand(c Campaign, e Evidence, samples []DemandSample) (r DemandReport, err error) {
	if err = c.Validate(); err != nil {
		return r, err
	}
	digest, err := c.SHA256()
	if err != nil {
		return r, err
	}
	if e.FixtureSHA != digest || e.Seed != c.Scenario.Seed || e.Duration != c.Scenario.Duration || e.Step != c.Scenario.Step || len(e.Expected) != len(c.Scenario.Probes) {
		return r, errors.New("demand evidence campaign mismatch")
	}
	for i, p := range c.Scenario.Probes {
		if e.Expected[i] != p {
			return r, errors.New("demand evidence schedule mismatch")
		}
	}
	if _, err = InspectEvidence(e, c.Scenario.Sliding); err != nil {
		return r, err
	}
	if len(samples) != len(e.Intervals) {
		return r, errors.New("incomplete demand samples")
	}
	r.Up = make([]DirectionBalance, len(c.Workloads))
	r.Down = make([]DirectionBalance, len(c.Workloads))
	phase := 0
	for i, sample := range samples {
		interval := e.Intervals[i]
		if sample.Start != interval.Start {
			return r, fmt.Errorf("demand sample %d grid mismatch", i)
		}
		for phase+1 < len(c.Workloads) && sample.Start >= c.Workloads[phase].Until {
			phase++
		}
		w := c.Workloads[phase]
		for dir, d := range []DirectionDemand{sample.Up, sample.Down} {
			offer, balances, claimed := w.Up, r.Up, interval.Up
			if dir == 1 {
				offer, balances, claimed = w.Down, r.Down, interval.Down
			}
			current := &balances[phase]
			if offer.Streams == 0 {
				if d.Generated != 0 || d.ReadyThroughout {
					return r, fmt.Errorf("phase %d direction %d: unexpected workload", phase, dir)
				}
			} else {
				if d.Generated%w.UnitBytes != 0 {
					return r, fmt.Errorf("phase %d direction %d: incomplete source unit", phase, dir)
				}
				if offer.Saturated {
					if !d.ReadyThroughout {
						return r, fmt.Errorf("phase %d direction %d: source not continuously ready", phase, dir)
					}
				} else {
					if finiteBudget(offer, w.UnitBytes, w.Until-w.At) == 0 {
						return r, errors.New("finite workload cannot generate a complete unit")
					}
					if d.ReadyThroughout {
						return r, fmt.Errorf("phase %d direction %d: finite offer marked saturated", phase, dir)
					}
					before := finiteBudget(offer, w.UnitBytes, sample.Start-w.At)
					after := finiteBudget(offer, w.UnitBytes, sample.Start+e.Step-w.At)
					if d.Generated != after-before {
						return r, fmt.Errorf("phase %d direction %d: finite workload mismatch", phase, dir)
					}
				}
			}
			generated, carry := bits.Add64(current.Generated, d.Generated, 0)
			if carry != 0 {
				return r, errors.New("source counter overflow")
			}
			current.Generated = generated
			var sum uint64
			previous := -1
			for _, v := range d.Delivered {
				if v.Phase <= previous || v.Phase > phase || v.Bytes == 0 {
					return r, errors.New("invalid or duplicate sink origin")
				}
				previous = v.Phase
				b := &balances[v.Phase]
				total, carry := bits.Add64(b.Delivered, v.Bytes, 0)
				if carry != 0 || total > b.Generated {
					return r, errors.New("sink exceeds source payload")
				}
				b.Delivered = total
				if v.Phase == phase {
					b.ByDeadline = total
				}
				// Bulk throughput is credited only to the same phase. Draining previous
				// phases may still be observed here but is not eligible current goodput.
				if v.Phase == phase {
					sum = v.Bytes
				}
			}
			if sum != claimed {
				return r, fmt.Errorf("interval %d direction %d: goodput origin mismatch", i, dir)
			}
		}
	}
	return r, nil
}

// GateDemand adds candidate completion constraints to evidence inspection.
// Finite work must complete within its phase; all accepted qualification
// workload must drain by the end of the declared campaign. Deliberately
// interrupted campaigns need a separate explicit recovery contract.
func GateDemand(c Campaign, e Evidence, samples []DemandSample) (DemandReport, error) {
	r, err := InspectDemand(c, e, samples)
	if err != nil {
		return r, err
	}
	for i, w := range c.Workloads {
		for dir, b := range []DirectionBalance{r.Up[i], r.Down[i]} {
			o := w.Up
			if dir == 1 {
				o = w.Down
			}
			if b.Delivered != b.Generated {
				return r, fmt.Errorf("phase %d direction %d: undrained payload", i, dir)
			}
			if o.Streams > 0 && !o.Saturated && b.ByDeadline != b.Generated {
				return r, fmt.Errorf("phase %d direction %d: finite workload missed deadline", i, dir)
			}
		}
	}
	return r, nil
}

// GateObservedCampaign composes existing metric/admission gates with workload
// integrity. It is the strict entry point for a future independent runner.
func GateObservedCampaign(c Campaign, e Evidence, admission []AdmissionSample, demand []DemandSample, p CampaignPolicy) (CampaignReport, error) {
	if _, err := GateDemand(c, e, demand); err != nil {
		return CampaignReport{}, err
	}
	return GateFixedGrantCampaign(c, e, admission, p)
}
