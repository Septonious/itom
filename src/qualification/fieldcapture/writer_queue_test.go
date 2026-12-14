package main

import "testing"

func TestLeadPacketBehindTwoAppends(t *testing.T) {
	// The submitter can be blocked even before both tag completions have
	// reached the trace. One earlier request finishes exactly at 1300 us.
	a := [9]int64{1000, 300, 10, 4, 1, 100, 0, 42, -1}
	b := [9]int64{1050, 400, 10, 4, 1, 100, 0, 42, -1}
	late := [9]int64{1800, 10, 10, 4, 1, 100, 0, 42, 600}
	for _, tc := range []struct {
		name        string
		index       int
		value       int64
		full, other int
	}{
		{"same socket", 8, 600, 1, 0},
		{"at completion", 8, 500, 0, 1},
		{"at second start", 8, 750, 0, 1},
		{"replacement", 7, 43, 0, 1},
		{"different account", 2, 3, 0, 1},
		{"CONTROL", 3, 3, 0, 0},
		{"missing queue", 8, -1, 0, 0},
		{"before trace", 8, 1801, 0, 0},
		{"failed", 4, -1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := late
			c[tc.index] = tc.value
			m := dataQueueTiming(stream{{Commands: [][9]int64{c, b}}, {Commands: [][9]int64{a}}})
			f := m["data_append_queue_two_pending"]
			if f.N != tc.full || f.N == 1 && f.MedianMS != 0.6 || m["data_append_queue_below_two"].N != tc.other {
				t.Fatal(m)
			}
		})
	}
}
