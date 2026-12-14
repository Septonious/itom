package main

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// Overlay on src/qualification/provider. This isolates only the two writer
// services in the same two-second observation bin. It is neither a complete
// echo nor a bound for a probe spanning bins. Exclude missing pairs rather
// than treating an unobserved command as a zero-cost publication.
func TestObservedWriterSensitivity(t *testing.T) {
	const tag = 6 * time.Millisecond
	start := time.Unix(100, 0)
	for _, name := range []string{"rc16-a", "rc16-b", "rc22-home", "rc22-cell"} {
		f := fieldTail{route: name, capture: observedRuns[name]}
		if f.capture == nil || !f.bindGrant("a01,a02,a03,a04,a05,a06,a07,a08") {
			t.Fatal(name)
		}
		for index, phase := range []string{"idle", "download", "upload", "post_load"} {
			f.mark(phase, start)
			bins := f.capture[index]
			if len(bins[0]) == 0 || len(bins[0]) != len(bins[1]) {
				t.Fatal(name, phase)
			}
			for slot, account := range *f.slots.Load() {
				var samples []time.Duration
				for i, phone := range bins[0] {
					if phone.append[slot] == 0 || bins[1][i].append[slot] == 0 {
						continue
					}
					at := start.Add(time.Duration(2*i+1) * time.Second)
					var standard, split time.Duration
					for _, server := range []bool{false, true} {
						f.earlyVisible = false
						cost := f.serviceForControl(at, true, account, server, tag)
						before, after := f.splitControlTime(true, cost, tag)
						f.earlyVisible = true
						earlier, later := f.splitControlTime(true, cost, tag)
						if cost <= 0 || before != cost || after != tag || earlier*2 != before || earlier+later != before+after {
							t.Fatalf("%s %s %s bin %d server=%t: service %v, ordinary %v+%v, split %v+%v", name, phase, account, i, server, cost, before, after, earlier, later)
						}
						standard += before
						split += earlier
					}
					if split*2 != standard {
						t.Fatal("asymmetric split")
					}
					samples = append(samples, standard)
				}
				n := len(samples)
				if n == 0 {
					t.Fatal("no paired writer observations", name, phase, account)
				}
				slices.Sort(samples)
				median := (samples[(n-1)/2] + samples[n/2]) / 2
				fmt.Printf("%s %s %s %d/%d %v %v %v %v\n", name, phase, account, n, len(bins[0]), samples[0], median, samples[(95*n-1)/100], samples[n-1])
			}
		}
	}
}
