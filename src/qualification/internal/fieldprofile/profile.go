// Package fieldprofile is the only interchange between private trace analysis
// and the generated provider. It contains numeric timing bins only.
package fieldprofile

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"
)

const Interval = 250 * time.Millisecond
const MaxBins = 300 * time.Second / Interval

const LargeDataBytes = 256 << 10

// Block holds a first-row wait on one physical reader. Both times
// are milliseconds from this bin's start. Until can extend past the
// bin boundary. The next bin also carries the remaining interval.
type Block struct{ Start, Until uint16 }
type Bin struct {
	Fetch, Append, Data   [8]uint16
	ControlRead, DataRead [8]Block
}
type Matrix [4][2][]Bin

func (m *Matrix) format() (string, int) {
	version, fields := "rc8-250ms", 2
	for _, sides := range m {
		for _, bins := range sides {
			for _, b := range bins {
				if b.ControlRead != [8]Block{} || b.DataRead != [8]Block{} {
					return "rc18-250ms", 3
				}
				if b.Data != [8]uint16{} {
					version, fields = "rc16-250ms", 3
				}
			}
		}
	}
	return version, fields
}

// Legacy profiles keep their original bytes and SHA. A different row
// version prevents old readers silently dropping the DATA timing class.
func (m *Matrix) Write(w io.Writer) error {
	version, fields := m.format()
	out := csv.NewWriter(w)
	for phase, sides := range m {
		for side, bins := range sides {
			for i, b := range bins {
				row := []string{version, strconv.Itoa(phase), strconv.Itoa(side), strconv.Itoa(i)}
				for _, v := range [][8]uint16{b.Fetch, b.Append, b.Data}[:fields] {
					for _, ms := range v {
						row = append(row, strconv.Itoa(int(ms)))
					}
				}
				if version == "rc18-250ms" {
					for _, group := range [2][8]Block{b.ControlRead, b.DataRead} {
						for _, v := range group {
							row = append(row, strconv.Itoa(int(v.Start)), strconv.Itoa(int(v.Until)))
						}
					}
				}
				if err := out.Write(row); err != nil {
					return err
				}
			}
		}
	}
	out.Flush()
	return out.Error()
}

func Read(r io.Reader) (*Matrix, error) {
	in := csv.NewReader(r)
	// csv.Reader fixes the number of fields from the first record.
	m := new(Matrix)
	for {
		row, err := in.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if !(len(row) == 20 && row[0] == "rc8-250ms" || len(row) == 28 && row[0] == "rc16-250ms" || len(row) == 60 && row[0] == "rc18-250ms") {
			return nil, fmt.Errorf("unknown timing format")
		}
		var v [59]uint16
		for i, s := range row[1:] {
			n, err := strconv.ParseUint(s, 10, 16)
			if err != nil {
				return nil, err
			}
			v[i] = uint16(n)
		}
		p, s, i := v[0], v[1], int(v[2])
		if p >= 4 || s >= 2 || i >= int(MaxBins) || i != len(m[p][s]) {
			return nil, fmt.Errorf("out of order or out of bounds")
		}
		b := Bin{Fetch: [8]uint16(v[3:11]), Append: [8]uint16(v[11:19]), Data: [8]uint16(v[19:27])}
		if len(row) == 60 {
			j := 27
			for _, group := range []*[8]Block{&b.ControlRead, &b.DataRead} {
				for i := range group {
					block := Block{v[j], v[j+1]}
					if block != (Block{}) && (block.Start >= uint16(Interval/time.Millisecond) || block.Until <= block.Start || block.Until-block.Start > MaxBlockMS) {
						return nil, fmt.Errorf("invalid reader block")
					}
					group[i] = block
					j += 2
				}
			}
		}
		m[p][s] = append(m[p][s], b)
	}
	for _, sides := range m {
		if len(sides[0]) == 0 || len(sides[0]) != len(sides[1]) {
			return nil, fmt.Errorf("incomplete paired phase")
		}
	}
	return m, nil
}
