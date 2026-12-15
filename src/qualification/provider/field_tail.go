package main

import (
	"sync/atomic"
	"time"

	"itom.local/qualification/internal/fieldprofile"
)

// Rounded two-second histograms of the last CONTROL APPEND on the
// eight active lines during the two RC5 downloads (oldest row first).
// These are endpoint totals, including possible local serialization.
// Treating the excess as extra service is a stress hypothesis. It must
// never change the normal qualification fixture or the DATA timers.
type envelope [8][8]int

var directPhone = envelope{
	{139, 158, 159, 169, 175, 183, 196, 251},
	{179, 203, 206, 222, 259, 265, 302, 319},
	{190, 192, 203, 241, 327, 570, 775, 815},
	{141, 175, 182, 191, 201, 208, 310, 351},
	{135, 139, 142, 143, 172, 174, 192, 198},
	{166, 193, 193, 220, 221, 223, 256, 273},
	{138, 162, 162, 174, 178, 180, 191, 208},
	{135, 140, 162, 166, 175, 185, 187, 209},
}

var directServer = envelope{
	{131, 171, 172, 175, 189, 198, 203, 230},
	{120, 125, 189, 194, 224, 272, 280, 318},
	{104, 106, 109, 132, 140, 151, 254, 300},
	{89, 94, 109, 112, 115, 144, 149, 160},
	{85, 90, 99, 106, 112, 146, 165, 184},
	{108, 119, 126, 145, 180, 188, 205, 212},
	{89, 89, 104, 109, 111, 114, 132, 173},
	{83, 85, 87, 110, 111, 114, 129, 165},
}

var exitPhone = envelope{
	{84, 88, 96, 101, 103, 104, 113, 246},
	{91, 102, 102, 112, 136, 156, 196, 242},
	{111, 120, 141, 148, 168, 175, 182, 201},
	{104, 111, 155, 160, 163, 207, 220, 259},
	{108, 125, 129, 201, 213, 222, 240, 242},
	{105, 144, 156, 159, 188, 196, 199, 237},
	{94, 100, 111, 111, 124, 146, 155, 161},
	{103, 103, 121, 122, 147, 151, 163, 225},
}

var exitServer = envelope{
	{80, 81, 82, 95, 96, 100, 101, 120},
	{108, 121, 147, 175, 191, 191, 214, 250},
	{81, 85, 90, 99, 99, 104, 114, 125},
	{82, 84, 89, 102, 106, 109, 111, 128},
	{76, 83, 98, 103, 114, 118, 123, 128},
	{77, 79, 81, 100, 101, 101, 102, 125},
	{78, 79, 85, 92, 97, 98, 118, 121},
	{80, 84, 85, 92, 97, 98, 100, 121},
}

type fieldTail struct {
	slots        atomic.Pointer[[8]string]
	capture      *fieldprofile.Matrix
	dataApplied  [2]atomic.Uint64
	fetchApplied [2]atomic.Uint64
	rc6          atomic.Pointer[rc6Phase]
	earlyVisible bool
	ordinal      bool
	route        string
	start        atomic.Pointer[time.Time]
	applied      [2]atomic.Uint64
}

func (f *fieldTail) mark(phase string, now time.Time) {
	if f.capture != nil || f.route == "rc6" || f.route == "rc6-lines" || f.route == "rc6-adverse" {
		index := 0
		switch phase {
		case "idle":
		case "download":
			index = 1
		case "upload":
			index = 2
		case "post_load":
			index = 3
		default:
			f.rc6.Store(nil)
			return
		}
		f.rc6.Store(&rc6Phase{at: now, index: index})
		return
	}
	if phase == "download" {
		f.start.Store(&now)
	} else {
		f.start.Store(nil)
	}
}

func fieldRank(user string, bin int) int {
	rank := 0
	for i := range user {
		rank = (rank*10 + int(user[i])) % 8
	}
	return (rank + 3*bin) % 8
}

// The paired fixture rotates a permutation of the negotiated grant. Historical
// envelopes retain the original alias calculation for exact reproductions.
func (f *fieldTail) rank(user string, bin int) int {
	if !f.ordinal {
		return fieldRank(user, bin)
	}
	if slots := f.slots.Load(); slots != nil {
		for i, name := range slots {
			if name == user {
				return (i + 3*bin) % len(slots)
			}
		}
	}
	return -1
}

func (f *fieldTail) service(now time.Time, user string, server bool, tag time.Duration) time.Duration {
	if f == nil {
		return 0
	}
	if f.route == "rc6" || f.route == "rc6-lines" || f.route == "rc6-adverse" {
		return f.rc6Delay(now, user, server, tag)
	}
	start := f.start.Load()
	if start == nil {
		return 0
	}
	d := now.Sub(*start)
	if d < 0 || d >= 16*time.Second {
		return 0
	}
	bin := int(d / (2 * time.Second))
	// Stable for a line throughout each bin. Rotate ranks between bins
	// rather than assuming a persistent identity for the slowest line.
	rank := f.rank(user, bin)
	if rank < 0 {
		return 0
	}
	sheet, link, side := &directPhone, 7*time.Millisecond, 0
	if f.route == "exit" {
		sheet = &exitPhone
	}
	if server {
		sheet, link, side = &directServer, 2*time.Millisecond, 1
		if f.route == "exit" {
			sheet = &exitServer
		}
	}
	f.applied[side].Add(1)
	return max(time.Millisecond, time.Duration(sheet[bin][rank])*time.Millisecond-tag-link)
}

func (f *fieldTail) control(folder string) bool {
	return isControlFolder(folder) || f != nil && appendMetricClass(folder) == "control"
}

func (f *fieldTail) serviceForControl(now time.Time, control bool, user string, server bool, tag time.Duration) time.Duration {
	if f == nil || !control {
		return 0
	}
	if f.capture != nil {
		return f.observedService(now, user, server, true, tag)
	}
	return f.service(now, user, server, tag)
}

// splitControlTime brackets an unobservable quantity in the captures. A tag
// measures connection occupancy, not the instant the reader could FETCH.
// In this sensitivity arm only, move half of the modeled CONTROL service
// behind visibility without making that connection available any earlier.
func (f *fieldTail) splitControlTime(control bool, service, tag time.Duration) (time.Duration, time.Duration) {
	if f != nil && f.earlyVisible && control && service > 0 {
		return service - service/2, tag + service/2
	}
	return service, tag
}
