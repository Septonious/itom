package conductor

import (
	"math"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestPacingBoundaries(t *testing.T) {
	f := controller(t)
	const interval = 3937500 * time.Nanosecond
	grant := func(d estimate.Direction, n uint64, at time.Duration) Ticket {
		t.Helper()
		ticket, retry, err := f.BeginPaced(1, d, 0, n, at)
		if err != nil || retry != 0 {
			t.Fatal(ticket, retry, err)
		}
		return ticket
	}
	wait := func(at, until time.Duration) {
		t.Helper()
		l := &f.lanes[up]
		used, sent, refill := l.used, l.sent, l.refill
		ticket, retry, err := f.BeginPaced(1, up, 1, 1, at)
		if ticket != (Ticket{}) || err != ErrBusy || retry != until || used != l.used || sent != l.sent || refill != l.refill {
			t.Fatal("incorrect hold", ticket, retry, err)
		}
	}
	a := grant(up, 512, 0)
	grant(up, 512, 0)
	wait(0, interval)
	grant(down, 1024, 0)
	finish(t, f, a, ms, estimate.Measured)
	wait(interval-1, interval)
	grant(up, 1024, interval+interval/8)
	wait(interval+interval/8, 2*interval)
	grant(up, 1024, time.Second)
	wait(time.Second, time.Second+interval)
	if _, err := f.Begin(1, up, 1, 1, time.Second); err != ErrInput {
		t.Fatal("bypass", err)
	}
	if _, _, err := f.BeginPaced(1, up, 0, 1, 0); err != ErrInput {
		t.Fatal("clock regression", err)
	}
	if _, _, err := f.BeginPaced(2, up, 0, 1, time.Hour); err != ErrEpoch {
		t.Fatal("stale epoch", err)
	}
	if _, _, err := f.BeginPaced(1, up, 0, 1, math.MaxInt64); err != ErrInput {
		t.Fatal("wrapped deadline", err)
	}
	grant(up, 1024, time.Second+interval)
	grant(up, 512, time.Second+2*interval)
	wait(time.Second+2*interval, 0) // Full flight needs progress, not a timer.
}

func TestPacingFullPathDoesNotConsumeBatch(t *testing.T) {
	f := controller(t)
	for range slots {
		if _, _, err := f.BeginPaced(1, up, 0, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, retry, err := f.BeginPaced(1, up, 0, 1024, ms*20); err != ErrBusy || retry != 0 {
		t.Fatal(retry, err)
	}
	if _, _, err := f.BeginPaced(1, up, 1, 1024, ms*20); err != nil {
		t.Fatal(err)
	}
	begin(t, f, down, ms*21)
	if _, _, err := f.BeginPaced(1, down, 0, 1, ms*21); err != ErrInput {
		t.Fatal(err)
	}
}

func TestPacingAllocations(t *testing.T) {
	f := controller(t)
	var now time.Duration
	allocs := testing.AllocsPerRun(1000, func() {
		now += 20 * ms
		ticket, _, err := f.BeginPaced(1, up, 0, 1024, now)
		if err != nil {
			t.Fatal(err)
		}
		if err = f.Finish(ticket, now+ms, estimate.Measured); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatal(allocs)
	}
}

func TestResponsivePacingAcrossFloors(t *testing.T) {
	cfg := Config{Accounts: 4, Unit: 1024, Ceiling: 16 << 10, Target: 200 * ms}
	for _, tc := range []struct {
		threshold, interval time.Duration
	}{
		{cfg.Target, 3937500 * time.Nanosecond},
		{300 * ms, 40 * ms},
		{400 * ms, 80 * ms},
	} {
		f, err := NewResponsiveFlight(1, 0, cfg)
		if err != nil {
			t.Fatal(err)
		}
		l := &f.lanes[up]
		l.limit, l.threshold = 4*cfg.Unit, tc.threshold
		for i, now := range []time.Duration{0, tc.interval, time.Second} {
			if _, retry, err := f.BeginPaced(1, up, i, cfg.Unit, now); err != nil || retry != 0 {
				t.Fatal(tc, now, retry, err)
			}
			if ticket, retry, err := f.BeginPaced(1, up, i, 1, now); err != ErrBusy || ticket != (Ticket{}) || retry != now+tc.interval {
				t.Fatal("bad retry", tc, now, retry, err)
			}
			if l.sample.Limited != (tc.threshold > cfg.Target) || l.used != uint64(i+1)*cfg.Unit || l.sent != cfg.Unit || f.lanes[down].sample.Limited {
				t.Fatal("hold changed accounting", tc, l.sample, l.used, l.sent)
			}
		}
		if _, _, err := f.BeginPaced(1, up, 0, 1, math.MaxInt64-tc.interval+1); err != ErrInput || f.last != time.Second {
			t.Fatal("overflow changed the clock", tc, err, f.last)
		}
	}
}

func TestResponsiveIntervalBounds(t *testing.T) {
	cfg := Config{Unit: 1024, Target: 200 * ms}
	l := lane{threshold: 400 * ms, limit: cfg.Unit}
	if got := l.pacingInterval(cfg); got != 320*ms {
		t.Fatal(got)
	}
	l.limit = 64 * cfg.Unit
	if got := l.pacingInterval(cfg); got != 10*ms {
		t.Fatal(got)
	}
	cfg.Target, l.threshold = time.Nanosecond, 2*time.Nanosecond
	if got := l.pacingInterval(cfg); got != time.Nanosecond {
		t.Fatal(got)
	}
}

// A wide flight has enough credit for two whole units in each of 32 batches.
// Neither failed admissions nor an unverified outcome can teach a faster pace.
func TestWideFlightPacingAndDrain(t *testing.T) {
	cfg := Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: 200 * ms}
	for _, create := range []func(uint64, time.Duration, Config) (*Flight, error){NewFlight, NewResponsiveFlight} {
		f, err := create(1, 0, cfg)
		if err != nil {
			t.Fatal(err)
		}
		grant := func(at time.Duration) Ticket {
			t.Helper()
			ticket, retry, err := f.BeginPaced(1, up, 0, cfg.Unit, at)
			if err != nil || retry != 0 {
				t.Fatal(ticket, retry, err)
			}
			return ticket
		}
		a, b := grant(0), grant(0)
		if _, retry, err := f.BeginPaced(1, up, 1, 1, 4*ms); err != ErrBusy || retry != 5*ms {
			t.Fatal("startup spacing", retry, err)
		}
		c, d := grant(5*ms), grant(5*ms)
		finish(t, f, a, 150*ms, estimate.Measured)
		finish(t, f, b, 151*ms, estimate.Ambiguous)
		finish(t, f, c, 152*ms, estimate.Timeout)
		if err := f.Finish(a, 153*ms, estimate.Measured); err != ErrTicket {
			t.Fatal("duplicate completion", err)
		}
		if f.lanes[up].used != cfg.Unit || f.lanes[down].pacingInterval(cfg) != 5*ms {
			t.Fatal("changed debt or opposite direction")
		}
		e, g := grant(154*ms), grant(154*ms)
		if _, retry, err := f.BeginPaced(1, up, 1, 1, 154*ms); err != ErrBusy || retry != 154*ms+150*ms*95/(100*32) {
			t.Fatal("expected overlap from verified receipt", retry, err)
		}
		finish(t, f, d, 165*ms, estimate.Measured)
		if got := f.lanes[up].pacingInterval(cfg); got != 5*ms {
			t.Fatal("slow service", got)
		}
		finish(t, f, e, 264*ms, estimate.Measured)
		if got := f.lanes[up].pacingInterval(cfg); got != 3937500*time.Nanosecond {
			t.Fatal("minimum spacing", got)
		}
		finish(t, f, g, 265*ms, estimate.Measured)
		if got := f.lanes[up].pacingInterval(cfg); got != 5*ms {
			t.Fatal("stale pacing after drain", got)
		}
	}
}

func TestPacingWindowBoundaries(t *testing.T) {
	cfg := Config{Unit: 64 << 10, Target: 200 * ms}
	l := lane{limit: 32*cfg.Unit - 1}
	if got := l.pacingInterval(cfg); got != 3937500*time.Nanosecond {
		t.Fatal("constrained cadence", got)
	}
	l.limit++
	for _, delay := range []time.Duration{0, 160 * ms, math.MaxInt64} {
		l.paceRTT = delay
		if got := l.pacingInterval(cfg); got != 5*ms {
			t.Fatal("wide window", delay, got)
		}
	}
	l.threshold = 400 * ms
	l.paceRTT = 100 * ms
	if got := l.pacingInterval(cfg); got != 10*ms {
		t.Fatal("elevated floor", got)
	}
}

func TestWideFlightOverlapNeedsConsecutiveEvidence(t *testing.T) {
	cfg := Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: 200 * ms}
	l := lane{limit: cfg.Ceiling}
	l.recordPace(cfg, 157*ms)
	l.recordPace(cfg, 150*ms)
	l.sample.Limited = true
	if got := l.pacingInterval(cfg); got != 138*ms/32 || l.noOverlap != 0 {
		t.Fatal("single slow completion suppressed overlap", got, l.noOverlap)
	}
	l.recordPace(cfg, 157*ms)
	l.recordPace(cfg, 158*ms)
	l.recordPace(cfg, 150*ms)
	if got := l.pacingInterval(cfg); got != 150*ms/32 {
		t.Fatal("missing conservative interval", got)
	}
	for range 4 {
		l.agePace(MaxTick)
	}
	if got := l.pacingInterval(cfg); got != 138*ms/32 {
		t.Fatal("expired hold still affects pacing", got)
	}
	l.recordPace(cfg, 170*ms)
	l.recordPace(cfg, 170*ms)
	l.agePace(MaxTick + 1)
	if l.paceRTT != 0 || l.noOverlap != 0 {
		t.Fatal("stale timing after missed tick")
	}
	l.limit = 16 * cfg.Unit
	l.recordPace(cfg, 170*ms)
	l.recordPace(cfg, 170*ms)
	if l.noOverlap != 0 || l.pacingInterval(cfg) != 3937500*time.Nanosecond {
		t.Fatal("constrained window changed")
	}
}

func TestPacingIntermittentDemand(t *testing.T) {
	cfg := Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: 200 * ms}
	f, err := NewResponsiveFlight(1, 0, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var pending []Ticket
	grant := func(path int, at time.Duration) {
		t.Helper()
		ticket, _, err := f.BeginPaced(1, up, path, cfg.Unit, at)
		if err != nil {
			t.Fatal(err)
		}
		pending = append(pending, ticket)
	}
	for i := range 34 {
		grant(i%cfg.Accounts, time.Duration(i/2)*5*ms)
	}
	for i, ticket := range pending[:32] {
		finish(t, f, ticket, 150*ms+time.Duration(i/2)*5*ms, estimate.Measured)
	}
	l := &f.lanes[up]
	grant(0, 226*ms) // A long scheduling stall.
	grant(1, 226*ms)
	if _, retry, err := f.BeginPaced(1, up, 2, cfg.Unit, 227*ms); err != ErrBusy || retry == 0 {
		t.Fatal(retry, err)
	}
	grant(2, 234*ms) // Late retry after a refused grant.
	if l.gapSeen || l.burst != 0 {
		t.Fatal("mistook a late retry for intermittent demand")
	}
	grant(3, 242*ms)
	if !l.gapSeen || l.burst != 0 {
		t.Fatal("one gap must not accelerate pacing")
	}
	grant(4, 249*ms)
	if l.burst == 0 || l.pacingInterval(cfg) != minimumInterval(cfg.Target) || f.lanes[down].burst != 0 {
		t.Fatal("missing or cross-direction burst")
	}
	// Revocation takes effect on the next batch without waiting for Tick.
	finish(t, f, pending[32], 250*ms, estimate.Ambiguous)
	if l.pacingInterval(cfg) == minimumInterval(cfg.Target) {
		t.Fatal("ambiguous receipt retained burst")
	}
	for _, ticket := range pending[33:] {
		finish(t, f, ticket, 251*ms, estimate.Measured)
	}
	if l.used != 0 || l.burst != 0 || l.gapSeen || l.blocked {
		t.Fatal("stale burst after drain")
	}
}

func TestPacingBurstGuards(t *testing.T) {
	cfg := Config{Accounts: 8, Unit: 64 << 10, Ceiling: 4 << 20, Target: 200 * ms}
	clean := Sample{Verified: 32, VerifiedBytes: cfg.Ceiling / 2}
	fresh := lane{limit: cfg.Ceiling, paceRTT: 150 * ms, sample: clean}
	for _, change := range []func(*lane){
		func(l *lane) { l.sample.VerifiedBytes-- },
		func(l *lane) { l.limit -= cfg.Unit },
		func(l *lane) { l.threshold = cfg.Target + 1 },
		func(l *lane) { l.sample.NearLimit = true },
		func(l *lane) { l.sample.Timeouts++ },
		func(l *lane) { l.sample.Ambiguous++ },
		func(l *lane) { l.blocked = true },
	} {
		l := fresh
		change(&l)
		for range 2 {
			l.observeGap(cfg, 2*ms, 5*ms)
		}
		if l.burst != 0 {
			t.Fatal("unqualified burst", l.sample)
		}
	}
	l := fresh
	l.observeGap(cfg, 2*ms, 5*ms)
	l.ageBurst(clean, MinTick)
	l.observeGap(cfg, 2*ms, 5*ms)
	if l.burst != 0 {
		t.Fatal("gaps crossed a tick")
	}
	l.observeGap(cfg, 2*ms, 5*ms)
	if l.burst != 2*time.Second {
		t.Fatal("burst did not arm")
	}
	for _, s := range []Sample{{}, {Overdue: 1, Verified: 1}, {NearLimit: true, Verified: 1}, {Timeouts: 1, Verified: 1}, {Ambiguous: 1, Verified: 1}, {Late: 1, Verified: 1}} {
		tmp := l
		tmp.ageBurst(s, MinTick)
		if tmp.burst != 0 {
			t.Fatal("retained stale evidence", s)
		}
	}
	stale := l
	stale.ageBurst(clean, MaxTick+1)
	if stale.burst != 0 {
		t.Fatal("missed tick")
	}
	l.ageBurst(clean, MaxTick)
	if l.burst != time.Second {
		t.Fatal("wrong burst age")
	}
	l.ageBurst(clean, MaxTick)
	if l.burst != 0 {
		t.Fatal("burst did not expire")
	}
}
