package main

import (
	"strings"
	"time"

	"itom.local/qualification/internal/fieldprofile"
)

// Bind once to the production grant, which can include non-prefix accounts.
// Never remap a slow slot in the middle of a run.
func (f *fieldTail) bindGrant(value string) bool {
	names := strings.Split(value, ",")
	if len(names) != 8 {
		return false
	}
	var slots [8]string
	for i, name := range names {
		if len(name) != 3 || name[0] != 'a' || name[1] < '0' || name[1] > '1' || name[2] < '0' || name[2] > '9' || name == "a00" || name > "a15" {
			return false
		}
		for _, prior := range slots[:i] {
			if name == prior {
				return false
			}
		}
		slots[i] = name
	}
	f.slots.CompareAndSwap(nil, &slots)
	return *f.slots.Load() == slots
}

// Independently recorded endpoints. Each row keeps the same eight ordinal
// accounts throughout the run. Values are observation envelopes, not measured
// one-way delays. Zero indicates no fresh sample and leaves the fixture alone.
type serviceBin struct {
	fetch, append [8]uint16
}
type serviceCapture [4][2][]serviceBin

func (f *fieldTail) sample(now time.Time, user string, server bool) (*fieldprofile.Bin, int, int, time.Duration) {
	if f == nil || f.capture == nil {
		return nil, 0, 0, 0
	}
	phase := f.rc6.Load()
	if phase == nil || now.Before(phase.at) {
		return nil, 0, 0, 0
	}
	side, base := 0, 6*time.Millisecond
	if server {
		side, base = 1, 2*time.Millisecond
	} else if f.route == "rc22-cell" || f.route == "rc8-cell" {
		base = 31 * time.Millisecond
	}
	rows := f.capture[phase.index][side]
	i := int(now.Sub(phase.at) / f.interval())
	if i >= len(rows) {
		return nil, 0, 0, 0
	}
	slots := f.slots.Load()
	if slots == nil {
		return nil, 0, 0, 0
	}
	line := -1
	for j, name := range slots {
		if name == user {
			line = j
			break
		}
	}
	if line < 0 {
		return nil, 0, 0, 0
	}
	return &rows[i], side, line, base
}

// This stress case changes tag occupancy only. Subtract the link
// allowance and elapsed service. Never add a whole observed duration
// to the existing tag delay or change when mail becomes visible.
func (f *fieldTail) dataTagDelay(now time.Time, user string, server bool, size int64, visible, tag time.Duration) time.Duration {
	if size < fieldprofile.LargeDataBytes {
		return tag
	}
	row, side, line, base := f.sample(now, user, server)
	if row == nil || row.Data[line] == 0 {
		return tag
	}
	f.dataApplied[side].Add(1)
	return max(tag, time.Duration(row.Data[line])*time.Millisecond-base-visible)
}

func (f *fieldTail) observedService(now time.Time, user string, server bool, writer bool, tag time.Duration) time.Duration {
	row, side, line, base := f.sample(now, user, server)
	if row == nil {
		return 0
	}
	if writer {
		v := row.Append[line]
		if v == 0 {
			return 0
		}
		f.applied[side].Add(1)
		return max(time.Millisecond, time.Duration(v)*time.Millisecond-base-tag)
	}
	d := time.Duration(row.Fetch[line])*time.Millisecond - base
	if d <= 0 {
		return 0
	}
	f.fetchApplied[side].Add(1)
	return d
}
