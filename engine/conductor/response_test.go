package conductor

import (
	"itom.local/engine/estimate"
	"testing"
	"time"
)

func TestResponseFloorNeedsFreshWindows(t *testing.T) {
	var r responseFloor
	const target = 200 * ms
	window := func(span, expected time.Duration, values ...time.Duration) {
		t.Helper()
		for _, v := range values {
			r.record(v)
		}
		if got := r.next(span, target); got != expected {
			t.Fatalf("threshold %v, want %v", got, expected)
		}
	}
	window(MinTick, target, 300*ms, 290*ms, 310*ms)
	window(MinTick, 370*ms, 400*ms)
	window(MinTick, target, 150*ms)
	window(MaxTick+1, target, 400*ms)
	window(MinTick, target, 600*ms)
	window(MinTick, 2*target, 700*ms)
	window(MinTick, 2*target)
	window(MinTick, 2*target)
	window(MinTick, target)
}

func TestResponsivePreservesLateCountsAndIsolation(t *testing.T) {
	cfg := Config{Accounts: 4, Unit: 1024, Ceiling: 16 * 1024, Target: 200 * ms}
	if f, err := NewResponsiveFlight(0, 0, cfg); f != nil || err != ErrInput {
		t.Fatal(f, err)
	}
	f, err := NewResponsiveFlight(1, 0, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		now := time.Duration(i) * 300 * ms
		ticket := begin(t, f, up, now)
		finish(t, f, ticket, now+260*ms, estimate.Measured)
		plan := tick(t, f, now+300*ms)
		d := plan.Directions[up]
		if d.Late != 1 || d.Verified != 1 || d.VerifiedBytes != 1024 || plan.Directions[down].PressureAt != cfg.Target {
			t.Fatal(plan)
		}
		if i < 2 && (d.PressureAt != cfg.Target || d.PressureLate != 1) {
			t.Fatal("premature adaptation", d)
		}
		if i == 2 && (d.PressureAt != 340*ms || d.PressureLate != 0 || d.Limit > 7*1024) {
			t.Fatal("uncapped elevated floor", d)
		}
	}
	// Old tickets cannot make a replacement owner learn the old floor.
	ticket := begin(t, f, up, 900*ms)
	fresh, err := NewResponsiveFlight(2, 0, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Finish(ticket, time.Second, estimate.Measured) != ErrTicket {
		t.Fatal("stale receipt accepted")
	}
	if p, err := fresh.Tick(2, MinTick); err != nil || p.Directions[up].PressureAt != cfg.Target {
		t.Fatal(p, err)
	}
}

func TestResponsiveRecoveryStillRequiresDemandAndProgress(t *testing.T) {
	cfg := Config{Accounts: 4, Unit: 1024, Ceiling: 16 * 1024, Target: 200 * ms}
	l := lane{threshold: 340 * ms, limit: 4096, used: 2048}
	for _, s := range []Sample{
		{Limited: true, Overdue: 2, Verified: 1},
		{Limited: true, Overdue: 2, Verified: 2, Timeouts: 1},
		{Limited: true, Overdue: 2, Verified: 2, Ambiguous: 1},
		{Limited: true, Overdue: 2, Verified: 2, NewPressure: 1},
		{Limited: true, Overdue: 3, Verified: 3},
		{Verified: 4},
	} {
		for range 4 {
			if l.decide(s, MinTick, cfg) != Hold {
				t.Fatal("unjustified change", s)
			}
		}
	}
	healthy := Sample{Limited: true, Overdue: 2, Verified: 2}
	if l.decide(healthy, MinTick, cfg) != Hold || l.decide(healthy, MinTick, cfg) != Recover || l.limit != 6144 || l.used != 2048 {
		t.Fatal("recovery lost outstanding debt")
	}
}

func TestResponsiveGrowthTiers(t *testing.T) {
	cfg := Config{Accounts: 4, Unit: 1024, Ceiling: 16 << 10, Target: 200 * ms}
	for _, tc := range []struct {
		threshold time.Duration
		units     uint64
	}{
		{cfg.Target, 6}, {300 * ms, 8}, {300*ms + 1, 6},
	} {
		l := lane{threshold: tc.threshold, limit: 4 * cfg.Unit}
		ok := Sample{Limited: true, Verified: 3}
		if l.decide(ok, MinTick, cfg) != Hold || l.decide(ok, MinTick, cfg) != Recover || l.limit != tc.units*cfg.Unit {
			t.Fatal(tc, l.limit)
		}
	}
	l := lane{threshold: 400 * ms, limit: cfg.Ceiling, used: 8 * cfg.Unit}
	if l.decide(Sample{}, MinTick, cfg) != Protect || l.limit != 6*cfg.Unit || l.used != 8*cfg.Unit {
		t.Fatal("exposure cap refunded outstanding work", l.limit, l.used)
	}
}
