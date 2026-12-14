package mailstream

import (
	"testing"
	"time"
)

func TestReaderCadencePressureAndWake(t *testing.T) {
	for _, ms := range []int{2, 7, 31, 135, 205} {
		command := time.Duration(ms) * time.Millisecond
		var r readerCadence
		var elapsed time.Duration
		n := 0
		for elapsed < time.Second*30 {
			delay := r.afterEmpty(command, time.Millisecond)
			if delay < time.Millisecond || delay > 20*time.Millisecond || ms >= 31 && delay != time.Millisecond {
				t.Fatal(ms, delay)
			}
			elapsed += delay + command
			n++
		}
		if n > 1515 {
			t.Fatal("unbounded empty polls", ms, n)
		}
		t.Logf("service=%dms old-empty=%d paced-empty=%d over 30 seconds", ms, (30000+ms)/(ms+1), n)
		r.empty = 0
		if d := r.afterEmpty(command, time.Millisecond); d > 6*time.Millisecond {
			t.Fatal("slow restart", d)
		}
		if d := r.afterEmpty(command, 40*time.Millisecond); d != 40*time.Millisecond {
			t.Fatal("standby promoted")
		}
	}
}

func TestFeedbackServiceUnaffectedByOrdinal(t *testing.T) {
	now := time.Now()
	for shift := range 8 {
		l := &IMAPLink{}
		for i := range 8 {
			a := &mailAccountState{control: &mailPipe{}}
			d := []int{135, 187, 108, 142, 6, 7, 6, 6}[(i+shift)%8]
			a.control.latency.Store(int64(time.Duration(d) * time.Millisecond))
			a.control.latencyAt.Store(now.UnixNano())
			l.accounts = append(l.accounts, a)
		}
		if d := l.feedbackServiceDelay(now.UnixNano()); d != 12*time.Millisecond {
			t.Fatal("selective stall", shift, d)
		}
		for _, a := range l.accounts {
			a.control.latency.Store(int64(85 * time.Millisecond))
		}
		if d := l.feedbackServiceDelay(now.UnixNano()); d != 24*time.Millisecond {
			t.Fatal("shared overload")
		}
		for _, at := range []time.Time{now.Add(-time.Millisecond), now.Add(4 * time.Second)} {
			if d := l.feedbackServiceDelay(at.UnixNano()); d != 16*time.Millisecond {
				t.Fatal("stale or future sample")
			}
		}
	}
}

// Sensitivity study only. No Rambler throttle threshold is known. Every
// second an overloaded reader pays an extra 135 ms in the next second.
// Compare with a fixed slow reader to make sure we don't claim that pacing
// removes delays caused independently of offered command volume.
func TestReaderPressureFeedback(t *testing.T) {
	for _, base := range []time.Duration{2 * time.Millisecond, 7 * time.Millisecond} {
		for _, threshold := range []int{80, 100, 120} {
			for _, paced := range []bool{false, true} {
				var r readerCadence
				var next time.Duration
				overloaded := false
				stalled, total := 0, 0
				for second := 1; second <= 30; second++ {
					service := base
					if overloaded {
						stalled++
						service += 135 * time.Millisecond
					}
					n := 0
					for next < time.Duration(second)*time.Second {
						n++
						delay := time.Millisecond
						if paced {
							delay = r.afterEmpty(service, delay)
						}
						next += service + delay
					}
					total += n
					overloaded = n > threshold
				}
				if paced && stalled > 1 || !paced && stalled < 14 {
					t.Fatal(base, threshold, paced, stalled)
				}
				t.Logf("service=%v limit=%d paced=%t empty=%d stalled-seconds=%d", base, threshold, paced, total, stalled)
			}
		}
	}
	var r readerCadence
	for range 200 {
		if r.afterEmpty(135*time.Millisecond, time.Millisecond) != time.Millisecond {
			t.Fatal("amplified fixed stall")
		}
	}
	for range 32 {
		r.empty = 0
		for range 3 {
			if r.afterEmpty(2*time.Millisecond, time.Millisecond) != time.Millisecond {
				t.Fatal("delayed active burst")
			}
		}
	}
}
