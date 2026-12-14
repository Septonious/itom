package main

import "time"

// Independently recorded endpoints. Each row keeps the same eight ordinal
// accounts throughout the run. Values are observation envelopes, not measured
// one-way delays. Zero indicates no fresh sample and leaves the fixture alone.
type serviceBin struct {
	fetch, append [8]uint16
}
type serviceCapture [4][2][]serviceBin

func (f *fieldTail) observedService(now time.Time, user string, server bool, writer bool, tag time.Duration) time.Duration {
	if f == nil || f.capture == nil || len(user) != 3 || user[:2] != "a0" || user[2] < '1' || user[2] > '8' {
		return 0
	}
	phase := f.rc6.Load()
	if phase == nil || now.Before(phase.at) {
		return 0
	}
	side, base := 0, 6*time.Millisecond
	if server {
		side, base = 1, 2*time.Millisecond
	} else if f.route == "rc22-cell" {
		base = 31 * time.Millisecond
	}
	rows := f.capture[phase.index][side]
	i := int(now.Sub(phase.at) / (2 * time.Second))
	if i >= len(rows) {
		return 0
	}
	line := user[2] - '1'
	if writer {
		v := rows[i].append[line]
		if v == 0 {
			return 0
		}
		f.applied[side].Add(1)
		return max(time.Millisecond, time.Duration(v)*time.Millisecond-base-tag)
	}
	d := time.Duration(rows[i].fetch[line])*time.Millisecond - base
	if d <= 0 {
		return 0
	}
	f.fetchApplied[side].Add(1)
	return d
}
