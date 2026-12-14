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
		Active: 2, Guarded: 1, ControlSlow: 1, PublicationSamples: 1, PublicationCapped: 1,
		MedianFlightBytes: 5e6, MedianAllowanceBytes: 9e6, MedianPaceMbps: 144, PeakCeilingMbps: 256,
		BulkRTT: distribution{2, 200, 250, 300, 300}, ControlRTT: distribution{1, 150, 150, 150, 150},
	}
	if got := r.Phases["download"].Sender; got == nil || *got != want {
		t.Fatalf("download: %+v", got)
	}
	want = senderEvidence{Side: "phone", Windows: 1, Active: 1, Limited: 1, MedianFlightBytes: 3e6}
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
