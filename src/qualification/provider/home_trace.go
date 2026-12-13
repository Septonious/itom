package main

import "time"

// RC3 ready-line IMAP command snapshots in ms. The transport fixture
// adds its own userspace scheduling delay to this propagation model.
// These are separate from visibility, tag completion and exit latency.
func homeCommandRTTs(server bool) []time.Duration {
	ms := []int{5, 6, 6, 7, 5, 6, 8, 6, 6, 7, 6, 5, 6, 6, 7, 6}
	if server {
		ms = []int{2, 2, 2, 3, 2, 2, 2, 2, 2, 3, 2, 2, 2, 2, 2, 2}
	}
	out := make([]time.Duration, len(ms))
	for i, v := range ms {
		out[i] = time.Duration(v) * time.Millisecond
	}
	return out
}
