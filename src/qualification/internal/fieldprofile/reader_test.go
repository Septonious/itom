package fieldprofile

import (
	"bytes"
	"testing"
)

func TestReaderBoundaries(t *testing.T) {
	var m Matrix
	for phase := range m {
		for side := range m[phase] {
			m[phase][side] = make([]Bin, 2)
		}
	}
	bins := m[1][0]
	if err := BlockReader(bins, 0, true, 241000, 500000); err != nil {
		t.Fatal(err)
	}
	if bins[0].ControlRead[0] != (Block{241, 500}) || bins[1].ControlRead[0] != (Block{0, 250}) {
		t.Fatal("phase boundary")
	}
	for _, v := range [][3]int64{{-1, 0, 500000}, {8, 0, 500000}, {1, -1, 250000}, {1, 500000, 250000}, {1, 0, 5000001}, {0, 1000, 200000}} {
		if err := BlockReader(bins, int(v[0]), true, v[1], v[2]); err == nil {
			t.Fatal(v)
		}
	}
	for _, bad := range []Block{{250, 300}, {5, 4}, {0, 5001}} {
		bins[0].ControlRead[0] = bad
		var buf bytes.Buffer
		if err := m.Write(&buf); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(&buf); err == nil {
			t.Fatal(bad)
		}
	}
}
