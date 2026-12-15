package main

import (
	"testing"
	"time"
)

func TestFieldTailEndsAfterDownload(t *testing.T) {
	t0 := time.Now()
	for _, tc := range []struct {
		route         string
		phone, server int
	}{{"direct", 815, 300}, {"exit", 201, 125}} {
		f := &fieldTail{route: tc.route}
		at := t0.Add(5 * time.Second)
		peak := func(server bool) int {
			var d time.Duration
			for _, user := range []string{"a01", "a02", "a03", "a04", "a05", "a06", "a07", "a08"} {
				d = max(d, f.service(at, user, server, 6*time.Millisecond))
			}
			return int(d.Milliseconds())
		}
		if peak(false) != 0 {
			t.Fatal("delay before download")
		}
		f.mark("download", t0)
		if peak(false) != tc.phone-13 || peak(true) != tc.server-8 {
			t.Fatal(tc.route, "wrong service bin")
		}
		if f.service(t0.Add(16*time.Second), "a02", false, 0) != 0 {
			t.Fatal("unbounded delay")
		}
		f.mark("upload", at)
		if peak(false) != 0 || peak(true) != 0 {
			t.Fatal("tail leaked into upload")
		}
	}
}

func TestFieldTailCompactNames(t *testing.T) {
	t0 := time.Now()
	f := &fieldTail{route: "direct"}
	f.mark("download", t0)
	for _, class := range []string{"CU", "CD", "DU", "DD"} {
		name := "abcd-" + class + "-123456-A"
		d := f.serviceForControl(t0, f.control(name), "a01", false, 6*time.Millisecond)
		if (d > 0) != (class[0] == 'C') || (*fieldTail)(nil).control(name) {
			t.Fatal(name, d)
		}
	}
}

func TestEarlyVisibilityPreservesSerializedBudget(t *testing.T) {
	for _, f := range []*fieldTail{nil, {}, {earlyVisible: true}} {
		for _, control := range []bool{false, true} {
			for _, d := range []time.Duration{0, 1, 93 * time.Millisecond, 802 * time.Millisecond} {
				const tag = 6 * time.Millisecond
				before, after := f.splitControlTime(control, d, tag)
				want := d
				if f != nil && f.earlyVisible && control {
					want -= d / 2
				}
				if before != want || before+after != d+tag {
					t.Fatalf("%v %v %v %v", control, d, before, after)
				}
			}
		}
	}
}

func TestRC6ServiceByPhase(t *testing.T) {
	t0 := time.Now()
	f := &fieldTail{route: "rc6"}
	const tag = 6 * time.Millisecond
	for _, tc := range []struct {
		phase              string
		bin, phone, server int
	}{{"idle", 1, 151, 326}, {"download", 0, 208, 262}, {"upload", 6, 406, 889}, {"post_load", 2, 156, 366}} {
		f.mark(tc.phase, t0)
		at := t0.Add(time.Duration(2*tc.bin) * time.Second)
		for _, server := range []bool{false, true} {
			link, want := 6*time.Millisecond, tc.phone
			if server {
				link, want = 2*time.Millisecond, tc.server
			}
			var peak time.Duration
			for _, user := range []string{"a01", "a02", "a03", "a04", "a05", "a06", "a07", "a08"} {
				peak = max(peak, f.serviceForControl(at, true, user, server, tag))
				if f.serviceForControl(at, false, user, server, tag) != 0 {
					t.Fatal("DATA contaminated")
				}
			}
			if got := peak + tag + link; got != time.Duration(want)*time.Millisecond {
				t.Fatalf("%s server=%v peak %v", tc.phase, server, got)
			}
		}
		for _, dt := range []time.Duration{-1, 16 * time.Second} {
			if f.service(t0.Add(dt), "a01", false, tag) != 0 {
				t.Fatal("service outside observed bins")
			}
		}
		t0 = t0.Add(20 * time.Second)
	}
	f.mark("stop", t0)
	if f.service(t0, "a01", false, tag) != 0 {
		t.Fatal("residual after stop")
	}
}

func TestRC6CohortKeepsSlotAndBracketsStandby(t *testing.T) {
	t0 := time.Now()
	for _, tc := range []struct {
		route   string
		penalty int
	}{{"rc6-lines", 0}, {"rc6-adverse", 100}} {
		f := &fieldTail{route: tc.route}
		f.mark("download", t0)
		for _, sample := range []struct {
			bin           int
			who           string
			phone, server int
		}{
			{3, "a01", 105, 111}, {3, "a09", 71 + tc.penalty, 66 + tc.penalty}, {4, "a10", 63 + tc.penalty, 61 + tc.penalty},
		} {
			at := t0.Add(time.Duration(sample.bin) * 2 * time.Second)
			if phone, server := f.service(at, sample.who, false, 0).Milliseconds()+6, f.service(at, sample.who, true, 0).Milliseconds()+2; int(phone) != sample.phone || int(server) != sample.server {
				t.Fatalf("%v got %d %d", sample, phone, server)
			}
		}
		for _, user := range []string{"", "a00", "a11", "a20", "a/2"} {
			if f.service(t0, user, true, 0) != 0 {
				t.Fatal("assigned unobserved timing", user)
			}
		}
	}
}

func TestGrantOrdinalUsesAllEightRanks(t *testing.T) {
	grant := "a01,a02,a03,a04,a05,a06,a09,a10"
	for _, route := range []string{"direct", "exit"} {
		f := &fieldTail{route: route, ordinal: true}
		if f.rank("a01", 0) != -1 || !f.bindGrant(grant) || !f.bindGrant(grant) ||
			f.bindGrant("a01,a02,a03,a04,a05,a06,a10,a09") {
			t.Fatal("expected one fixed grant in negotiated order")
		}
		now := time.Now()
		f.mark("download", now)
		for bin := range 8 {
			seen := [8]bool{}
			for i, user := range f.slots.Load() {
				rank := f.rank(user, bin)
				if rank != (i+3*bin)%8 || seen[rank] {
					t.Fatalf("%s bin %d rank %d for %s", route, bin, rank, user)
				}
				seen[rank] = true
			}
		}
		if f.service(now, "a07", false, 0) != 0 || f.service(now, "a09", true, 0) <= 0 {
			t.Fatal("service must be restricted to the bound grant")
		}
	}
}
