package main

import (
	"testing"
	"time"
)

func TestPairedReaderEnvelopes(t *testing.T) {
	start := time.Unix(100, 0)
	for name, capture := range observedRuns {
		for i, phase := range capture {
			if len(phase[0]) == 0 || len(phase[0]) != len(phase[1]) {
				t.Fatal(name, i)
			}
		}
		f := fieldTail{route: name, capture: capture.matrix()}
		if !f.bindGrant("a01,a02,a03,a04,a05,a06,a07,a08") {
			t.Fatal("grant")
		}
		f.mark("download", start)
		for _, side := range []bool{false, true} {
			for _, at := range []time.Time{start.Add(-time.Nanosecond), start.Add(time.Minute)} {
				if f.observedService(at, "a01", side, false, 0) != 0 {
					t.Fatal("out of window", name)
				}
			}
			for _, invalid := range []string{"a00", "a09", "a10", "a0", ""} {
				if f.service(start, invalid, side, 0) != 0 {
					t.Fatal("unobserved line", name)
				}
			}
		}
		f.mark("unknown", start)
		if f.observedService(start, "a01", false, false, 0) != 0 {
			t.Fatal("stale phase")
		}
	}
}

func TestRC22AsymmetricStall(t *testing.T) {
	start := time.Unix(300, 0)
	f := fieldTail{route: "rc22-home", capture: observedRuns["rc22-home"].matrix()}
	if !f.bindGrant("a01,a02,a03,a04,a05,a06,a07,a08") {
		t.Fatal("grant")
	}
	f.mark("download", start)
	for _, x := range []struct {
		id            string
		phone, server time.Duration
	}{
		{"a01", 0, 0}, {"a02", 129, 1}, {"a04", 0, 105}, {"a06", 102, 83}, {"a07", 0, 203},
	} {
		if f.observedService(start, x.id, false, false, 0) != x.phone*time.Millisecond ||
			f.observedService(start, x.id, true, false, 0) != x.server*time.Millisecond {
			t.Fatalf("misaligned %s", x.id)
		}
	}
	if f.serviceForControl(start, true, "a02", false, 6*time.Millisecond) != 64*time.Millisecond ||
		f.serviceForControl(start, false, "a02", false, 0) != 0 {
		t.Fatal("wrong role or double-counted latency")
	}
	f.mark("post_load", start)
	if f.observedService(start, "a02", false, false, 0) >= 100*time.Millisecond {
		t.Fatal("persistent stall after recovery")
	}
}

func TestObservedGrantMapping(t *testing.T) {
	f := fieldTail{route: "rc22-home", capture: observedRuns["rc22-home"].matrix()}
	if f.bindGrant("a01,a02,a03,a04,a05,a06,a07,a07") || !f.bindGrant("a01,a02,a03,a04,a05,a06,a09,a10") || f.bindGrant("a01,a02,a03,a04,a05,a06,a07,a08") {
		t.Fatal("bad grant accepted")
	}
	start := time.Now()
	f.mark("download", start)
	if f.observedService(start, "a10", false, false, 0) != 136*time.Millisecond || f.observedService(start, "a08", false, false, 0) != 0 {
		t.Fatal("diversified account escaped capture")
	}
}
