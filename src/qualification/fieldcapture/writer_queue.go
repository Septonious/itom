package main

import "slices"

// Compare the lead packet's queue time with the two DATA APPEND slots on
// its own physical writer. Entries arrive in completion order and may span
// multiple windows. A socket replacement or a simultaneous start is not
// evidence of waiting behind an earlier publication.
type dataWriter struct{ account, socket int64 }
type writerIntervals struct{ starts, finishes, queued []int64 }

func dataQueueTiming(rows stream) map[string]distribution {
	writers := map[dataWriter]*writerIntervals{}
	for _, w := range rows {
		for _, c := range w.Commands {
			if c[3] != 4 || c[7] == 0 || c[1] <= 0 {
				continue
			}
			key := dataWriter{c[2], c[7]}
			v := writers[key]
			if v == nil {
				v = new(writerIntervals)
				writers[key] = v
			}
			v.starts = append(v.starts, c[0])
			v.finishes = append(v.finishes, c[0]+c[1])
			if c[4] > 0 && c[8] >= 0 && c[8] <= c[0] {
				v.queued = append(v.queued, c[0], c[8])
			}
		}
	}
	var full, other []int64
	for _, v := range writers {
		slices.Sort(v.starts)
		slices.Sort(v.finishes)
		for i := 0; i < len(v.queued); i += 2 {
			wait := v.queued[i+1]
			at := v.queued[i] - wait
			started, _ := slices.BinarySearch(v.starts, at)
			finished, _ := slices.BinarySearch(v.finishes, at+1)
			if started-finished >= 2 {
				full = append(full, wait)
			} else {
				other = append(other, wait)
			}
		}
	}
	return map[string]distribution{
		"data_append_queue_two_pending": summarize(full),
		"data_append_queue_below_two":   summarize(other),
	}
}
