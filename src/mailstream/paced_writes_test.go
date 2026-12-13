package mailstream

import (
	"testing"
	"time"
)

func TestPacedWritesKeepLatencySensitiveTrafficOffBulk(t *testing.T) {
	for _, tc := range []struct {
		name   string
		gap    time.Duration
		size   int
		steady bool
	}{
		{"download-cadence", 25 * time.Millisecond, 66, true},
		{"upload-cadence", 50 * time.Millisecond, 66, true},
		{"compressed", time.Millisecond, 64, false},
		{"large", 25 * time.Millisecond, 1200, false},
		{"tls-trailer", time.Millisecond, 32, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p pacedWrites
			now := time.Unix(1, 0)
			var lastBulk time.Time
			used := 0
			for i := range 600 {
				if p.restart(now, tc.gap, used) {
					used = 0
				}
				fast := streamWritePriority(tc.size, used, tc.gap, now.Sub(lastBulk))
				if !fast {
					lastBulk = now
				}
				if tc.steady && !fast || !tc.steady && i > 200 && fast {
					t.Fatal(i, fast)
				}
				used = min(4097, used+tc.size)
				now = now.Add(tc.gap)
			}
		})
	}
}
