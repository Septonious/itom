package mailstream

import (
	"testing"
	"time"
)

func TestRC13CapacityReportIdentityAndBounds(t *testing.T) {
	now := time.Unix(1000, 0)
	want := CapacityReport{Sequence: 7, ReceivedAtMS: now.UnixMilli(), Demand: true, Progress: true, Fresh: true, Congested: true, Severe: true, Ready: 8, BaselineSamples: 6, Rate: 12_000_000, Queue: 20_000_000, Epoch: 3, QualityAtMS: now.UnixMilli() - 100, AppRTT: 140, CommandP95: 24, PublicationP95: 71, ExcessMS: 40}
	b := encodeCapacityReport(want)
	got, err := decodeCapacityReport(b, 7, now)
	if err != nil || *got != want {
		t.Fatalf("roundtrip %+v %v", got, err)
	}
	for _, mutate := range []func([]byte){func(b []byte) { b[0] = 1 }, func(b []byte) { b[1] = 21 }, func(b []byte) { b[2] |= 128 }, func(b []byte) { b[19] = 65 }, func(b []byte) { b[20] = 128 }, func(b []byte) { b[7] = 255 }, func(b []byte) { b[15] = 255 }} {
		bad := append([]byte(nil), b...)
		mutate(bad)
		if _, err := decodeCapacityReport(bad, 7, now); err == nil {
			t.Fatal("invalid report accepted")
		}
	}
	if _, err := decodeCapacityReport(b[:22], 7, now); err == nil {
		t.Fatal("legacy report accepted")
	}
	if _, err := decodeCapacityReport(b, 0, now); err == nil {
		t.Fatal("zero sequence accepted")
	}
}
