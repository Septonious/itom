package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"itom.local/qualification/internal/fieldprofile"
)

func TestFieldProfileCadenceAndGrant(t *testing.T) {
	var m fieldprofile.Matrix
	for i := range m {
		for side := range m[i] {
			m[i][side] = make([]fieldprofile.Bin, 2)
			m[i][side][1].Append[6] = uint16(106 + side)
			m[i][side][0].Fetch[7] = 19
		}
	}
	var b bytes.Buffer
	if err := m.Write(&b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "p.csv")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := loadFieldProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	f := fieldTail{capture: c, route: "rc8-home"}
	if !f.bindGrant("a01,a02,a03,a04,a05,a06,a09,a10") {
		t.Fatal("grant")
	}
	t0 := time.Unix(100, 0)
	f.mark("download", t0)
	ms := time.Millisecond
	for _, tc := range []struct {
		at             int
		line           string
		server, writer bool
		want           int
	}{
		{0, "a10", false, false, 13}, {249, "a10", true, false, 17}, {250, "a10", false, false, 0},
		{249, "a09", false, true, 0}, {250, "a09", false, true, 94}, {250, "a09", true, true, 99},
		{499, "a07", true, true, 0}, {500, "a09", false, true, 0},
	} {
		got := f.observedService(t0.Add(ms*time.Duration(tc.at)), tc.line, tc.server, tc.writer, 6*ms)
		if got != time.Duration(tc.want)*ms {
			t.Fatal(tc, got)
		}
	}
	for _, bad := range [][]byte{nil, b.Bytes()[:10], append(bytes.Clone(b.Bytes()), b.Bytes()...)} {
		if _, err := fieldprofile.Read(bytes.NewReader(bad)); err == nil {
			t.Fatal("invalid timing series")
		}
	}
}

func TestDataStressTagBudget(t *testing.T) {
	var m fieldprofile.Matrix
	for i := range m {
		for side := range m[i] {
			m[i][side] = make([]fieldprofile.Bin, 2)
		}
	}
	var legacy, extended bytes.Buffer
	if err := m.Write(&legacy); err != nil || !bytes.HasPrefix(legacy.Bytes(), []byte("rc8-250ms,")) {
		t.Fatal(err)
	}
	m[1][1][0].Data[6] = 432
	m[1][0][0].Data[6] = 402
	if err := m.Write(&extended); err != nil || !bytes.HasPrefix(extended.Bytes(), []byte("rc16-250ms,")) {
		t.Fatal(err)
	}
	if _, err := fieldprofile.Read(bytes.NewReader(bytes.Replace(extended.Bytes(), []byte("rc16-"), []byte("rc8-"), 1))); err == nil {
		t.Fatal("mixed timing rows")
	}
	c, err := fieldprofile.Read(&extended)
	if err != nil {
		t.Fatal(err)
	}
	f := fieldTail{capture: c, route: "rc8-home"}
	start := time.Unix(100, 0)
	f.mark("download", start)
	const ms = time.Millisecond
	const size = fieldprofile.LargeDataBytes
	delay := func(user string, server bool, bytes int64, at, visible time.Duration) time.Duration {
		return f.dataTagDelay(start.Add(at), user, server, bytes, visible, 6*ms)
	}
	if delay("a09", true, size, 0, 80*ms) != 6*ms {
		t.Fatal("unbound grant")
	}
	if !f.bindGrant("a01,a02,a03,a04,a05,a06,a09,a10") {
		t.Fatal("grant")
	}
	if delay("a09", true, size, 249*ms, 80*ms) != 350*ms || delay("a09", false, size, 0, 80*ms) != 316*ms {
		t.Fatal("wrong occupancy budget")
	}
	if delay("a09", true, size, 250*ms, 80*ms) != 6*ms || delay("a09", true, size-1, 0, 80*ms) != 6*ms || delay("a10", true, size, 0, 80*ms) != 6*ms || delay("a09", true, size, 0, 450*ms) != 6*ms {
		t.Fatal("changed ordinary tag")
	}
	if f.dataApplied[0].Load() != 1 || f.dataApplied[1].Load() != 2 {
		t.Fatal("bad sample count")
	}
}

func TestFieldStallEndsOnOriginalDeadline(t *testing.T) {
	var m fieldprofile.Matrix
	for i := range m {
		for side := range m[i] {
			m[i][side] = make([]fieldprofile.Bin, 8)
		}
	}
	// The 1632 ms DATA read in the first RC17 upload waited 1167 ms for row one.
	if err := fieldprofile.BlockReader(m[2][1], 6, false, 133000, 1167000); err != nil {
		t.Fatal(err)
	}
	if err := fieldprofile.BlockReader(m[1][1], 5, true, 144000, 499000); err != nil {
		t.Fatal(err)
	}
	m[1][1][2].Fetch[5] = 20
	var buf bytes.Buffer
	if err := m.Write(&buf); err != nil || !bytes.HasPrefix(buf.Bytes(), []byte("rc18-250ms,")) {
		t.Fatal(err)
	}
	c, err := fieldprofile.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	f := fieldTail{capture: c, route: "rc8-home"}
	start := time.Unix(100, 0)
	f.mark("upload", start)
	if !f.bindGrant("a01,a02,a03,a04,a05,a06,a09,a10") {
		t.Fatal("grant")
	}
	check := func(ms int, user string, server, control bool, want int, hit bool) {
		t.Helper()
		d, b := f.fieldReadDelay(start.Add(time.Duration(ms)*time.Millisecond), user, server, control)
		if b != hit || d != time.Duration(want)*time.Millisecond {
			t.Fatalf("at %d got %v/%v, want %d/%v", ms, d, b, want, hit)
		}
	}
	check(132, "a09", true, false, 0, false)
	check(133, "a09", true, false, 1165, true)
	check(133, "a09", false, false, 0, false)
	check(133, "a09", true, true, 0, false)
	check(133, "a10", true, false, 0, false)
	check(1000, "a09", true, false, 298, true)
	check(1300, "a09", true, false, 0, false)
	f.mark("download", start)
	check(133, "a09", true, false, 0, false)
	check(500, "a06", true, true, 141, true)
	check(630, "a06", true, true, 18, false)
	check(650, "a06", true, true, 18, false)
}
