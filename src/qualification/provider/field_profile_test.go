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
