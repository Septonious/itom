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

type Bin struct{ Fetch, Append [8]uint16 }
type Matrix [4][2][]Bin

func (m *Matrix) Write(w io.Writer) error {
	out := csv.NewWriter(w)
	for phase, sides := range m {
		for side, bins := range sides {
			for i, b := range bins {
				row := []string{"rc8-250ms", strconv.Itoa(phase), strconv.Itoa(side), strconv.Itoa(i)}
				for _, v := range [2][8]uint16{b.Fetch, b.Append} {
					for _, ms := range v {
						row = append(row, strconv.Itoa(int(ms)))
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
	in.FieldsPerRecord = 20
	m := new(Matrix)
	for {
		row, err := in.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if row[0] != "rc8-250ms" {
			return nil, fmt.Errorf("unknown timing format")
		}
		var v [19]uint16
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
		m[p][s] = append(m[p][s], Bin{[8]uint16(v[3:11]), [8]uint16(v[11:19])})
	}
	for _, sides := range m {
		if len(sides[0]) == 0 || len(sides[0]) != len(sides[1]) {
			return nil, fmt.Errorf("incomplete paired phase")
		}
	}
	return m, nil
}
