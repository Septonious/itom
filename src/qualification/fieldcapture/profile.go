package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"itom.local/qualification/internal/fieldprofile"
)

// Quarter-second bins preserve account identity and actual command start
// order at each end. Use an empty control FETCH for the no-payload sample.
// Queue dwell, the DATA path and relay processing are distinct observations.
func (a report) profile(p pair, bounds string) (*fieldprofile.Matrix, error) {
	if len(a.Slots) != 8 || a.Matched < 3 {
		return nil, errors.New("need one stable eight-account sweep and three matched replies")
	}
	lo, hi := a.ServerMinusPhoneLowerUS, a.ServerMinusPhoneUpperUS
	if lo > hi || hi-lo > fieldprofile.Interval.Microseconds() {
		return nil, errors.New("clock bounds do not fit one replay bin")
	}
	for _, s := range []summary{a.Phone, a.Server} {
		if s.PeakUnion > 8 || s.PeakEligible > 8 || s.Ceiling > 8 {
			return nil, errors.New("capture exceeds the eight-account replay budget")
		}
		if s.DroppedCommands != 0 || s.DroppedProbes != 0 || s.MaxGapUS > 1000000 {
			return nil, errors.New("recorder overflow or prolonged sampling gap")
		}
	}
	times, err := parseWindows(bounds)
	if err != nil {
		return nil, err
	}
	step := fieldprofile.Interval.Microseconds()
	var mapping [21]int
	var selected uint32
	for i, n := range a.Slots {
		mapping[n] = i + 1
		selected |= 1 << (n - 1)
	}
	m := new(fieldprofile.Matrix)
	var dataSeen [2]bool
	hasStall := false
	for phase := range m {
		start, end := times[2*phase], times[2*phase+1]
		ticks := (end - start) / step
		if ticks < 1 || ticks > int64(fieldprofile.MaxBins) {
			return nil, errors.New("invalid phase duration")
		}
		for side, rows := range p {
			shift := int64(0)
			if side == 1 {
				shift = (lo + hi) / 2
			}
			left, right := start+shift, end+shift
			if left < rows[0].ElapsedUS-step || right > rows[len(rows)-1].ElapsedUS {
				return nil, fmt.Errorf("phase %d outside side %d capture", phase, side)
			}
			type values [3][8][]int64
			bins := make([]values, ticks)
			m[phase][side] = make([]fieldprofile.Bin, ticks)
			var used [3]int
			var sweep bool
			for _, w := range rows {
				if side == 0 {
					for _, e := range w.Probes {
						if e.Kind != "sweep" || e.AtUS < left || e.AtUS >= right {
							continue
						}
						if e.Eligible & ^selected != 0 {
							return nil, errors.New("grant changed during phase")
						}
						if e.Eligible == selected {
							sweep = true
						}
					}
				}
				for _, c := range w.Commands {
					if c[0] < left || c[0] >= right || c[4] < 0 {
						continue
					}
					slot := mapping[c[2]] - 1
					if slot < 0 {
						continue
					}
					if a.StallStress && (c[3] == 1 || c[3] == 2) && c[4] > 0 && c[6] >= 200_000 {
						if c[6] > c[1] {
							return nil, errors.New("first row after command completion")
						}
						if err := fieldprofile.BlockReader(m[phase][side], slot, c[3] == 1, c[0]-left, c[6]); err != nil {
							return nil, err
						}
						hasStall = true
					}
					op := 0
					if a.DataStress && c[3] == 4 && c[5] >= fieldprofile.LargeDataBytes {
						op = 2
						dataSeen[side] = true
					} else if c[3] == 3 {
						op = 1
					} else if c[3] != 1 || (!a.ReaderStress && c[4] != 0) {
						continue
					}
					ms := max(1, (c[1]+500)/1000)
					if ms > 65535 {
						return nil, errors.New("command exceeds representable duration")
					}
					entry := &bins[(c[0]-left)/step][op][slot]
					*entry = append(*entry, ms)
					used[op]++
				}
			}
			if side == 0 && !sweep || used[0] == 0 || used[1] == 0 {
				return nil, fmt.Errorf("phase %d side %d has incomplete evidence", phase, side)
			}
			for tick, b := range bins {
				dst := &m[phase][side][tick]
				for op, t := range []*[8]uint16{&dst.Fetch, &dst.Append, &dst.Data} {
					for i, v := range b[op] {
						if len(v) == 0 {
							continue
						}
						// Stress repeats a high observed read cost throughout the
						// bin. This can amplify stalls and includes local handling.
						// Keep the default and all APPENDs at the median.
						slices.Sort(v)
						if op == 0 && a.ReaderStress {
							t[i] = uint16(v[(95*len(v)-1)/100])
							continue
						}
						t[i] = uint16((v[(len(v)-1)/2] + v[len(v)/2] + 1) / 2)
					}
				}
			}
		}
	}
	if a.DataStress && (!dataSeen[0] || !dataSeen[1]) {
		return nil, errors.New("need large DATA APPEND observations on both sides")
	}
	if a.StallStress && !hasStall {
		return nil, errors.New("no slow first-row waits in selected phases")
	}
	return m, nil
}

func parseWindows(bounds string) (times [8]int64, err error) {
	parts := strings.Split(bounds, ",")
	if len(parts) != 8 {
		return times, errors.New("expected four start,end pairs in seconds")
	}
	for i, part := range parts {
		d, err := time.ParseDuration(part + "s")
		if err != nil || d < 0 || d%fieldprofile.Interval != 0 {
			return times, errors.New("use nonnegative quarter-second boundaries")
		}
		times[i] = d.Microseconds()
		if i > 0 && times[i] < times[i-1] {
			return times, errors.New("overlapping or reversed phases")
		}
	}
	return times, nil
}
