package conductor_test

import (
	"testing"
	"time"

	q "itom.local/engine/qualification"
)

// Replay only equal release times. Preserve the physical decision, receipt
// and useful bytes at every position. All streams belong to one device.
// A different stream cannot take another device's grant.
func (w writeTrial) orderStudy(t *testing.T, d int, ends []time.Duration) {
	if !w.aligned {
		return
	}
	for _, policy := range []string{"fixed", "advance", "defer", "mirror"} {
		var last [paths]time.Duration
		var series [paths + 1][]time.Duration
		var held, extra [paths + 1]int
		for base := 0; base < len(ends); base += paths {
			seen := 0
			ready, group := w.ready(base), base/paths
			for slot, end := range ends[base : base+paths] {
				id := slot
				switch policy {
				case "advance":
					id = (slot + group) % paths
				case "defer":
					id = (slot + paths - group%paths) % paths
				case "mirror":
					if group%2 != 0 {
						id = paths - 1 - slot
					}
				}
				if seen&(1<<id) != 0 || w.ready(base+id) != ready || end <= ready {
					t.Fatal("invalid tie")
				}
				seen |= 1 << id
				last[id] = max(last[id], end)
				r := last[id] - ready
				for _, i := range [2]int{id, paths} {
					series[i] = append(series[i], r)
					if last[id] > end {
						held[i]++
						if end-ready <= homeTarget && r > homeTarget {
							extra[i]++
						}
					}
				}
			}
		}
		for i, s := range series {
			late := 0
			for _, r := range s {
				if r > homeTarget {
					late++
				}
			}
			dist, err := q.RTT(s)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("ORDER policy=%s dir=%d id=%d late=%d held=%d extra=%d times=%+v", policy, d, (i+1)%(paths+1), late, held[i], extra[i], dist)
		}
	}
}
