package main

import (
	"slices"

	"itom.local/mailstream"

	"itom.local/qualification/internal/fieldprofile"
)

// Active and all original sender metrics retain the historical high-flight
// threshold. LowFlight covers (0, activeBulkBytes] and carries no demand label.
// Both are offline descriptions of snapshots in the selected phase.
const activeBulkBytes = 2_000_000

type senderEvidence struct {
	Side                                                  string
	Windows, UncertainBoundaries, MissingDelivery, Active int
	senderGauges
	ZeroFlight, InvalidFlight int
	LowFlight                 lowFlightEvidence
}

type senderGauges struct {
	Guarded, Limited, ControlSlow                                            int
	PublicationSamples, PublicationCapped                                    int
	MedianFlightBytes, MedianAllowanceBytes, MedianPaceMbps, PeakCeilingMbps float64
	// Sender-side snapshots: BulkRTT is smoothed and ControlRTT is the
	// last observed value. They can repeat without a new receipt.
	BulkRTT, ControlRTT distribution
}

type lowFlightEvidence struct {
	MinExclusiveBulkBytes, MaxInclusiveBulkBytes int
	// Pending counts outstanding packet bytes and includes in-flight work.
	// Neither this gauge nor nonzero flight proves new application demand.
	Windows, PendingWindows                                              int
	MedianPendingBytes                                                   float64
	PeakPendingBytes                                                     int
	ComparableIntervals, NoDeliveryIntervals, PendingNoDeliveryIntervals int
	LongestNoDeliveryUS                                                  int64
	senderGauges
}

type senderSamples struct{ flight, allowance, pace, bulk, control []int64 }

func (s *senderSamples) observe(g *senderGauges, d *mailstream.FieldDelivery) {
	if d.Guard {
		g.Guarded++
	}
	if d.Limited {
		g.Limited++
	}
	if d.ControlSlow {
		g.ControlSlow++
	}
	// RC8–11 did not record the effective publication limit.
	if d.PublicationBytes > 0 {
		g.PublicationSamples++
		if d.PublicationBytes < d.Allowance {
			g.PublicationCapped++
		}
	}
	s.flight = append(s.flight, int64(d.BulkFlight))
	s.allowance = append(s.allowance, int64(d.Allowance))
	s.pace = append(s.pace, d.PaceBPS)
	g.PeakCeilingMbps = max(g.PeakCeilingMbps, float64(d.RateCeilingBPS)*8/1e6)
	if d.BulkUS > 0 {
		s.bulk = append(s.bulk, d.BulkUS)
	}
	if d.ControlUS > 0 {
		s.control = append(s.control, d.ControlUS)
	}
}
func (s *senderSamples) finish(g *senderGauges) {
	g.BulkRTT, g.ControlRTT = summarize(s.bulk), summarize(s.control)
	g.MedianFlightBytes = medianValue(s.flight)
	g.MedianAllowanceBytes = medianValue(s.allowance)
	g.MedianPaceMbps = medianValue(s.pace) * 8 / 1e6
}

// Compare only adjacent low-flight snapshots on the same sender's clock.
// Equal counters describe an observed gap in acknowledged, marked bulk bytes.
// Only the two endpoints say anything about pending bytes during that gap.
func (l *lowFlightEvidence) interval(prev, now *window, runUS int64) int64 {
	if prev == nil || prev.Sequence+1 != now.Sequence {
		return 0
	}
	dt := now.ElapsedUS - prev.ElapsedUS
	if dt <= 0 || dt > 2*fieldprofile.Interval.Microseconds() || now.Delivery.Delivered < prev.Delivery.Delivered {
		return 0
	}
	l.ComparableIntervals++
	if now.Delivery.Delivered != prev.Delivery.Delivered {
		return 0
	}
	l.NoDeliveryIntervals++
	if prev.Delivery.Pending > 0 && now.Delivery.Pending > 0 {
		l.PendingNoDeliveryIntervals++
	}
	runUS += dt
	l.LongestNoDeliveryUS = max(l.LongestNoDeliveryUS, runUS)
	return runUS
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
		s := &senderEvidence{Side: []string{"phone", "primary"}[i], LowFlight: lowFlightEvidence{MaxInclusiveBulkBytes: activeBulkBytes}}
		var high, low senderSamples
		var pending []int64
		var prevLow *window
		var runUS int64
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
			if d != nil && d.BulkFlight > 0 && d.BulkFlight <= activeBulkBytes {
				l := &s.LowFlight
				l.Windows++
				if d.Pending > 0 {
					l.PendingWindows++
				}
				pending = append(pending, int64(d.Pending))
				l.PeakPendingBytes = max(l.PeakPendingBytes, d.Pending)
				low.observe(&l.senderGauges, d)
				runUS = l.interval(prevLow, w, runUS)
				prevLow = w
				continue
			}
			prevLow = nil
			runUS = 0
			switch {
			case d == nil:
				s.MissingDelivery++
			case d.BulkFlight < 0:
				s.InvalidFlight++
			case d.BulkFlight == 0:
				s.ZeroFlight++
			default:
				s.Active++
				high.observe(&s.senderGauges, d)
			}
		}
		high.finish(&s.senderGauges)
		low.finish(&s.LowFlight.senderGauges)
		s.LowFlight.MedianPendingBytes = medianValue(pending)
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
