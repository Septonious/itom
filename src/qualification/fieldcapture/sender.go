package main

import (
	"slices"

	"itom.local/qualification/internal/fieldprofile"
)

// Restrict comparisons to sustained bulk transfer. Report every exclusion so
// ramp-up, sparse samples and slow links cannot be mistaken for zero pressure.
// This threshold affects the offline report only.
const activeBulkBytes = 2_000_000

type senderEvidence struct {
	Side                                                                     string
	Windows, UncertainBoundaries, MissingDelivery, Active                    int
	Guarded, Limited, ControlSlow                                            int
	PublicationSamples, PublicationCapped                                    int
	MedianFlightBytes, MedianAllowanceBytes, MedianPaceMbps, PeakCeilingMbps float64
	BulkRTT, ControlRTT                                                      distribution
}

// Use the same midpoint as the replay CSV. A window near either boundary
// may move in or out under another admissible clock offset.
func (r *report) describeSenders(p pair) {
	for i, key := range []string{"upload", "download"} {
		a, ok := r.Phases[key]
		if !ok {
			continue
		}
		var lo, hi int64
		if i == 1 {
			lo, hi = r.ServerMinusPhoneLowerUS, r.ServerMinusPhoneUpperUS
			if r.Matched < 3 || hi < lo || hi-lo > fieldprofile.Interval.Microseconds() {
				continue
			}
		}
		s := &senderEvidence{Side: []string{"phone", "primary"}[i]}
		var flight, allowance, pace, bulk, control []int64
		for _, w := range p[i] {
			earliest, latest := w.ElapsedUS-hi, w.ElapsedUS-lo
			if latest < a.StartUS || earliest >= a.EndUS {
				continue
			}
			if earliest < a.StartUS || latest >= a.EndUS {
				s.UncertainBoundaries++
			}
			at := w.ElapsedUS - (lo+hi)/2
			if at < a.StartUS || at >= a.EndUS {
				continue
			}
			s.Windows++
			d := w.Delivery
			if d == nil {
				s.MissingDelivery++
				continue
			}
			if d.BulkFlight <= activeBulkBytes {
				continue
			}
			s.Active++
			if d.Guard {
				s.Guarded++
			}
			if d.Limited {
				s.Limited++
			}
			if d.ControlSlow {
				s.ControlSlow++
			}
			// RC8–11 did not record the effective publication limit.
			if d.PublicationBytes > 0 {
				s.PublicationSamples++
				if d.PublicationBytes < d.Allowance {
					s.PublicationCapped++
				}
			}
			flight = append(flight, int64(d.BulkFlight))
			allowance = append(allowance, int64(d.Allowance))
			pace = append(pace, d.PaceBPS)
			s.PeakCeilingMbps = max(s.PeakCeilingMbps, float64(d.RateCeilingBPS)*8/1e6)
			if d.BulkUS > 0 {
				bulk = append(bulk, d.BulkUS)
			}
			if d.ControlUS > 0 {
				control = append(control, d.ControlUS)
			}
		}
		s.BulkRTT, s.ControlRTT = summarize(bulk), summarize(control)
		s.MedianFlightBytes = medianValue(flight)
		s.MedianAllowanceBytes = medianValue(allowance)
		s.MedianPaceMbps = medianValue(pace) * 8 / 1e6
		a.Sender = s
		r.Phases[key] = a
	}
}

func medianValue(v []int64) float64 {
	n := len(v)
	if n == 0 {
		return 0
	}
	slices.Sort(v)
	return (float64(v[(n-1)/2]) + float64(v[n/2])) / 2
}
