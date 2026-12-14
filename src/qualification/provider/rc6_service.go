package main

import "time"

// Eight ranks in each 2 s bin of the RC6 direct Wi-Fi capture. The two
// endpoints have independent runtime clocks. We use the nearest snapshot
// in each phase, without treating this as synchronized one-way timing.
// A ten-line grant overlap is resampled at the midpoints of eight octiles.
// These are last APPEND samples, not independent samples of every tag.
var rc6Service = [4][2]envelope{
	{ // idle
		{
			{99, 99, 121, 124, 125, 127, 137, 166},
			{98, 103, 104, 118, 126, 128, 131, 151},
			{99, 105, 112, 129, 130, 136, 146, 146},
			{99, 101, 115, 121, 125, 129, 135, 150},
			{98, 101, 123, 124, 125, 139, 142, 170},
			{99, 103, 107, 125, 126, 126, 144, 158},
			{97, 102, 105, 126, 130, 133, 149, 151},
			{99, 102, 107, 115, 117, 126, 130, 139},
		},
		{
			{95, 99, 115, 116, 119, 122, 126, 139},
			{93, 96, 101, 109, 112, 120, 133, 326},
			{94, 96, 100, 121, 121, 124, 128, 156},
			{96, 96, 99, 111, 115, 126, 130, 244},
			{91, 99, 116, 118, 125, 136, 150, 154},
			{92, 98, 105, 112, 120, 120, 124, 139},
			{91, 97, 99, 120, 128, 131, 138, 148},
			{94, 95, 103, 115, 119, 120, 134, 135},
		},
	},
	{ // download
		{
			{92, 101, 107, 112, 116, 127, 140, 208},
			{95, 104, 107, 125, 137, 137, 148, 200},
			{102, 114, 119, 121, 122, 125, 129, 130},
			{62, 71, 105, 111, 117, 122, 138, 139},
			{63, 69, 112, 118, 123, 126, 138, 141},
			{92, 103, 110, 120, 122, 124, 126, 146},
			{98, 104, 105, 121, 122, 123, 127, 145},
			{100, 110, 118, 133, 142, 143, 148, 153},
		},
		{
			{97, 99, 110, 120, 127, 143, 225, 262},
			{102, 116, 117, 117, 130, 137, 140, 149},
			{89, 101, 111, 112, 115, 119, 121, 123},
			{58, 66, 105, 111, 118, 120, 131, 159},
			{61, 68, 101, 109, 117, 122, 136, 145},
			{92, 96, 97, 114, 117, 118, 123, 150},
			{92, 92, 94, 118, 121, 125, 127, 132},
			{90, 96, 103, 107, 115, 122, 123, 234},
		},
	},
	{ // upload
		{
			{99, 99, 99, 120, 122, 123, 123, 141},
			{99, 105, 113, 127, 168, 175, 183, 229},
			{98, 102, 115, 123, 125, 142, 159, 191},
			{101, 102, 108, 121, 127, 134, 135, 145},
			{96, 114, 119, 122, 123, 134, 137, 149},
			{95, 105, 119, 130, 130, 138, 157, 177},
			{101, 106, 125, 126, 131, 132, 141, 406},
			{103, 107, 107, 123, 129, 130, 140, 206},
		},
		{
			{88, 95, 98, 112, 118, 119, 126, 139},
			{92, 94, 105, 117, 118, 125, 126, 196},
			{93, 95, 98, 106, 118, 123, 126, 167},
			{93, 98, 99, 113, 114, 114, 126, 144},
			{93, 95, 100, 115, 119, 123, 128, 145},
			{98, 99, 99, 114, 119, 119, 121, 171},
			{90, 103, 118, 120, 121, 128, 145, 889},
			{94, 98, 107, 107, 115, 118, 126, 155},
		},
	},
	{ // recovery
		{
			{99, 99, 99, 115, 118, 127, 166, 239},
			{96, 101, 103, 121, 122, 131, 138, 147},
			{99, 103, 103, 123, 124, 132, 141, 156},
			{100, 102, 106, 124, 129, 133, 134, 194},
			{103, 105, 106, 127, 127, 134, 158, 171},
			{105, 110, 110, 117, 123, 129, 151, 170},
			{105, 106, 123, 125, 125, 129, 136, 150},
			{97, 108, 117, 119, 120, 125, 134, 146},
		},
		{
			{94, 107, 109, 112, 117, 125, 129, 135},
			{97, 98, 98, 118, 119, 123, 123, 161},
			{105, 109, 110, 110, 121, 129, 132, 366},
			{96, 100, 110, 111, 117, 123, 130, 139},
			{97, 97, 101, 123, 123, 126, 127, 136},
			{98, 103, 103, 113, 120, 127, 129, 134},
			{100, 106, 111, 115, 121, 122, 130, 132},
			{94, 97, 105, 120, 120, 126, 130, 145},
		},
	},
}

// Keep selected ranks stable within a bin. Use only generated identities.
// Subtract the nominal network and post-visibility tag budgets exactly
// once. Both visibility models have the same total writer occupancy.
func (f *fieldTail) rc6Delay(now time.Time, user string, server bool, tag time.Duration) time.Duration {
	phase := f.rc6.Load()
	if phase == nil {
		return 0
	}
	elapsed := now.Sub(phase.at)
	if elapsed < 0 {
		return 0
	}
	if elapsed >= 16*time.Second {
		return 0
	}
	bin := int(elapsed / (2 * time.Second))
	side, link := 0, 6*time.Millisecond
	if server {
		side, link = 1, 2*time.Millisecond
	}
	var total int
	if f.route == "rc6" {
		total = int(rc6Service[phase.index][side][bin][fieldRank(user, bin)])
	} else {
		total = f.lineMillis(phase.index, side, bin, user)
		if total == 0 {
			return 0
		}
	}
	f.applied[side].Add(1)
	return max(time.Millisecond, time.Duration(total)*time.Millisecond-tag-link)
}

type rc6Phase struct {
	at    time.Time
	index int
}
