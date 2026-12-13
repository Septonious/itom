package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func TestFullBatchRefill(t *testing.T) {
	f := writerFlight(t, 4)
	cfg := f.cfg
	l := &f.lanes[up]
	l.burst = MinTick
	l.paceRTT = 150 * ms
	old := l.pacingInterval(cfg)
	if want := minimumInterval(cfg.Target); old != want || f.refillInterval(l, cfg.Unit) != max(time.Nanosecond, want*3/4) {
		t.Fatal("expected a shorter next interval")
	}
	if f.refillInterval(l, cfg.Unit-1) != old || f.refillInterval(&f.lanes[down], cfg.Unit) != 5*ms {
		t.Fatal("wrong size or direction")
	}
	for _, tc := range []struct {
		name   string
		change func(*Flight, *lane)
	}{
		{"no writer", func(f *Flight, l *lane) { f.writers = nil }},
		{"partial", func(_ *Flight, l *lane) { l.partialUnit = true }},
		{"narrow", func(f *Flight, l *lane) { f.cfg.Ceiling--; l.limit-- }},
		{"cut", func(f *Flight, l *lane) { f.cfg.Ceiling++ }},
		{"cold", func(_ *Flight, l *lane) { l.paceRTT = 0 }},
		{"expired", func(_ *Flight, l *lane) { l.burst = 0 }},
		{"raised", func(_ *Flight, l *lane) { l.threshold++ }},
		{"near", func(_ *Flight, l *lane) { l.sample.NearLimit = true }},
		{"ambiguous", func(_ *Flight, l *lane) { l.sample.Ambiguous++ }},
		{"timeout", func(_ *Flight, l *lane) { l.sample.Timeouts++ }},
		{"overdue", func(_ *Flight, l *lane) { l.sample.Overdue++ }},
		{"late", func(_ *Flight, l *lane) { l.sample.Late++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := writerFlight(t, 4)
			lane := &x.lanes[up]
			*lane = *l
			tc.change(x, lane)
			if x.refillInterval(lane, x.cfg.Unit) != lane.pacingInterval(x.cfg) {
				t.Fatal("unexpected acceleration")
			}
		})
	}
	f.cfg.Target = 1
	l.threshold = 1
	if f.refillInterval(l, cfg.Unit) != 1 {
		t.Fatal("zero interval")
	}
}

func TestFullBatchAdmissionAndDrain(t *testing.T) {
	f := writerFlight(t, 4)
	for i := range 4 {
		activeWriter(t, f, up, i)
	}
	l := &f.lanes[up]
	l.burst, l.paceRTT = MinTick, 150*ms
	unit := f.cfg.Unit
	next := minimumInterval(f.cfg.Target) * 3 / 4
	start := func(n uint64, at time.Duration) Ticket {
		ticket, retry, err := f.BeginAvailable(1, up, 0, n, at)
		if err != nil || retry != 0 {
			t.Fatal("grant", err, retry)
		}
		return ticket
	}
	a, b := start(unit, 0), start(unit, 0)
	if _, retry, err := f.BeginAvailable(1, up, 0, 1, 0); err != ErrBusy || retry != next || l.partialUnit {
		t.Fatal("busy changed the batch or its interval", err, retry)
	}
	c := start(unit-1, next)
	if !l.partialUnit || f.lanes[down].partialUnit || l.refill != next+minimumInterval(f.cfg.Target) {
		t.Fatal("partial command failed to restore ordinary pacing")
	}
	for _, ticket := range []Ticket{c, b, a} {
		if !l.partialUnit || f.WriterDone(ticket, true, 100*ms) != nil || f.Finish(ticket, 100*ms, estimate.Measured) != nil {
			t.Fatal("lost partial marker or liability")
		}
	}
	if l.partialUnit || l.used != 0 || l.burst != 0 {
		t.Fatal("stale flight state")
	}
}

func TestFullBatchProfileIsolation(t *testing.T) {
	d := ProfileDemand{testDemand(0, 4, 15), testDemand(1, 1, 16)}
	p := testProfile(t, testBudget(5, 1), d)
	f, err := p.Attach(p.Revision(), 0, 0, Config{Accounts: 5, Ceiling: 4 << 20, Unit: 64 << 10, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		verifiedPair(t, p, f, reserve(t, p, 0, i))
	}
	l := &f.lanes[up]
	l.burst, l.paceRTT = MinTick, 150*ms
	expect := func(short bool) {
		t.Helper()
		if (f.refillInterval(l, f.cfg.Unit) < l.pacingInterval(f.cfg)) != short {
			t.Fatal("profile gate", p.view.Sockets)
		}
	}
	expect(true)
	other := reserve(t, p, 1, 4)
	expect(false)
	if p.Verified(other) != nil {
		t.Fatal("verify")
	}
	expect(false)
	d[1].Target = 0
	updateProfile(t, p, d)
	expect(false)
	if p.Joined(other) != nil {
		t.Fatal("join")
	}
	expect(true)
}
