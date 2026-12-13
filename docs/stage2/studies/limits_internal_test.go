package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// Linked by a test overlay only. Inspect after dispatch on the same clock.
// Report independent barriers even when the first prevents a call to admit.
// A single free writer with an open slot removes the physical barrier.
func (f *Flight) AdmissionLimits(d estimate.Direction, at time.Duration) uint8 {
	l := &f.lanes[d]
	var mask, unavailable uint8
	if l.used >= f.cfg.Ceiling || f.cfg.Unit > f.cfg.Ceiling-l.used {
		mask |= 1
	} else if l.used >= l.limit || f.cfg.Unit > l.limit-l.used {
		mask |= 32 // the adaptive limit alone would withhold this unit
	}
	if at < l.refill && f.cfg.Unit > l.batchRoom(f.cfg.Unit) {
		mask |= 2
	}
	for p, w := range f.writers[d][:f.cfg.Accounts] {
		if w == nil || !w.ready {
			continue
		}
		if w.command != 0 {
			unavailable |= 8
			continue
		}
		for i := range l.work[p] {
			if l.work[p][i].id == 0 {
				return mask
			}
		}
		unavailable |= 16
	}
	if unavailable == 0 {
		unavailable = 4
	}
	return mask | unavailable
}

func TestAdmissionLimits(t *testing.T) {
	f, err := NewWriterFlight(1, 0, Config{Accounts: 2, Unit: 1024, Ceiling: 2048, Target: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	l := &f.lanes[0]
	check := func(at time.Duration, want uint8) {
		t.Helper()
		before := *l
		if got := f.AdmissionLimits(0, at); got != want || before != *l {
			t.Fatal("limits", got, want)
		}
	}
	check(0, 4)
	a, err := f.BindWriter(1, 0, 0, 0)
	if err != nil || a.SetReady(true, 0) != nil {
		t.Fatal("first")
	}
	check(0, 0)
	a.command = 1
	check(0, 8)
	b, err := f.BindWriter(1, 0, 1, 0)
	if err != nil || b.SetReady(true, 0) != nil {
		t.Fatal("second")
	}
	check(0, 0)
	for i := range l.work[1] {
		l.work[1][i].id = uint64(i + 2)
	}
	check(0, 8|16)
	l.limit, l.used = 1024, 1024
	check(0, 32|8|16)
	l.limit = f.cfg.Ceiling
	l.used = l.limit - 1024
	check(0, 8|16)
	l.used++
	check(0, 1|8|16)
	l.sent, l.refill = 2048, time.Millisecond
	check(0, 1|2|8|16)
	a.command = 0
	check(0, 1|2)
	check(time.Millisecond, 1)
	l.used = l.limit + 1024
	check(time.Millisecond, 1)
	l.used = 0
	check(0, 2)
	check(time.Millisecond, 0)
}
