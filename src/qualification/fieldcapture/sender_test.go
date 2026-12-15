package main

import (
	"testing"

	"itom.local/mailstream"
)

func TestSenderEvidenceUsesOneClockAndSeparatesLimits(t *testing.T) {
	r := report{Matched: 3, ServerMinusPhoneLowerUS: 90000, ServerMinusPhoneUpperUS: 110000, Phases: map[string]phase{
		"download": {StartUS: 1000000, EndUS: 2000000},
		"upload":   {StartUS: 2000000, EndUS: 3000000},
	}}
	// At the midpoint the first primary sample is included and the
	// last one excluded. Both lie within the alignment uncertainty.
	p := pair{
		{
			{ElapsedUS: 2000000, Delivery: &mailstream.FieldDelivery{BulkFlight: 3000000, Limited: true}},
			{ElapsedUS: 3000000, Delivery: &mailstream.FieldDelivery{BulkFlight: 5000000}},
		},
		{
			{ElapsedUS: 1100000, Delivery: &mailstream.FieldDelivery{
				BulkFlight: 4000000, Guard: true, ControlSlow: true, Allowance: 8000000,
				PublicationBytes: 4500000, BulkUS: 300000, PaceBPS: 16000000,
			}},
			{ElapsedUS: 1300000, Delivery: &mailstream.FieldDelivery{BulkFlight: activeBulkBytes}},
			{ElapsedUS: 1600000},
			{ElapsedUS: 1800000, Delivery: &mailstream.FieldDelivery{
				BulkFlight: 6000000, Allowance: 10000000, BulkUS: 200000, ControlUS: 150000,
				RateCeilingBPS: 32000000, PaceBPS: 20000000,
			}},
			{ElapsedUS: 2100000},
		},
	}
	r.describeSenders(p)
	want := senderEvidence{
		Side: "primary", Windows: 4, UncertainBoundaries: 2, MissingDelivery: 1,
		Active: 2, LowFlight: lowFlightEvidence{MaxInclusiveBulkBytes: activeBulkBytes, Windows: 1, senderGauges: senderGauges{MedianFlightBytes: activeBulkBytes}}, senderGauges: senderGauges{Guarded: 1, ControlSlow: 1, PublicationSamples: 1, PublicationCapped: 1,
			MedianFlightBytes: 5e6, MedianAllowanceBytes: 9e6, MedianPaceMbps: 144, PeakCeilingMbps: 256,
			BulkRTT: distribution{2, 200, 250, 300, 300}, ControlRTT: distribution{1, 150, 150, 150, 150}},
	}
	if got := r.Phases["download"].Sender; got == nil || *got != want {
		t.Fatalf("download: %+v", got)
	}
	want = senderEvidence{Side: "phone", LowFlight: lowFlightEvidence{MaxInclusiveBulkBytes: activeBulkBytes}, Windows: 1, Active: 1, senderGauges: senderGauges{Limited: 1, MedianFlightBytes: 3e6}}
	if got := r.Phases["upload"].Sender; got == nil || *got != want {
		t.Fatalf("upload: %+v", got)
	}
}

func TestSenderEvidenceNoUnalignedPrimary(t *testing.T) {
	for _, tc := range []struct {
		n      int
		lo, hi int64
	}{{2, 0, 0}, {3, 0, 250001}, {4, 5, 4}} {
		r := report{Matched: tc.n, ServerMinusPhoneLowerUS: tc.lo, ServerMinusPhoneUpperUS: tc.hi, Phases: map[string]phase{"download": {}, "upload": {}}}
		r.describeSenders(pair{})
		if r.Phases["download"].Sender != nil || r.Phases["upload"].Sender == nil {
			t.Fatal(tc)
		}
	}
}

func TestLowFlightBoundariesAndObservedDeliveryGaps(t *testing.T) {
	del := func(f, pending int, delivered uint64) *mailstream.FieldDelivery {
		return &mailstream.FieldDelivery{BulkFlight: f, Pending: pending, Delivered: delivered}
	}
	p := pair{{
		{Sequence: 1, ElapsedUS: 250000, Delivery: del(0, 2000, 0)},
		{Sequence: 2, ElapsedUS: 500000, Delivery: del(1, 0, 10)},
		{Sequence: 3, ElapsedUS: 750000, Delivery: del(activeBulkBytes, 7, 10)},
		{Sequence: 4, ElapsedUS: 1000000, Delivery: del(5, 11, 10)},
		{Sequence: 5, ElapsedUS: 1250000, Delivery: del(50, 20, 20)},
		{Sequence: 6, ElapsedUS: 1500000},
		{Sequence: 7, ElapsedUS: 1750000, Delivery: del(50, 20, 20)},
		{Sequence: 8, ElapsedUS: 2500000, Delivery: del(50, 20, 20)},
		{Sequence: 9, ElapsedUS: 2750000, Delivery: del(-1, 20, 20)},
		{Sequence: 10, ElapsedUS: 3000000, Delivery: del(activeBulkBytes+1, 20, 20)},
		{Sequence: 11, ElapsedUS: 3250000, Delivery: del(50, 20, 50)},
		{Sequence: 12, ElapsedUS: 3500000, Delivery: del(50, 20, 0)},
	}}
	p[0][2].Delivery.BulkUS = 200000
	p[0][2].Delivery.ControlUS = 800000
	p[0][2].Delivery.ControlSlow = true
	p[0][2].Delivery.Guard = true
	p[0][2].Delivery.Limited = true
	p[0][2].Delivery.Allowance = 2000
	p[0][2].Delivery.PublicationBytes = 1000
	r := report{Phases: map[string]phase{"upload": {StartUS: 250000, EndUS: 3750000}}}
	r.describeSenders(p)
	s := r.Phases["upload"].Sender
	l := s.LowFlight
	if s.Windows != 12 || s.MissingDelivery != 1 || s.InvalidFlight != 1 || s.ZeroFlight != 1 || s.Active != 1 || l.Windows != 8 ||
		l.MinExclusiveBulkBytes != 0 || l.MaxInclusiveBulkBytes != 2_000_000 || l.PendingWindows != 7 || l.MedianPendingBytes != 20 || l.PeakPendingBytes != 20 ||
		l.ComparableIntervals != 3 || l.NoDeliveryIntervals != 2 || l.PendingNoDeliveryIntervals != 1 || l.LongestNoDeliveryUS != 500000 ||
		l.BulkRTT != (distribution{1, 200, 200, 200, 200}) || l.ControlRTT != (distribution{1, 800, 800, 800, 800}) ||
		l.Guarded != 1 || l.Limited != 1 || l.ControlSlow != 1 || l.PublicationCapped != 1 || l.PublicationSamples != 1 || s.BulkRTT.N != 0 {
		t.Fatalf("incorrect flight strata or gap classification: %+v", s)
	}
}
