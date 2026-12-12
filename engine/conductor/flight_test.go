package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

const ms = time.Millisecond
const up = estimate.Upload
const down = estimate.Download

func controller(t *testing.T) *Flight {
	t.Helper()
	f, e := NewFlight(1, 0, Config{Accounts: 2, Unit: 1024, Ceiling: 4096, Target: 200 * ms})
	if e != nil {
		t.Fatal(e)
	}
	return f
}
func begin(t *testing.T, f *Flight, d estimate.Direction, at time.Duration) Ticket {
	t.Helper()
	ticket, e := f.Begin(1, d, 0, 1024, at)
	if e != nil {
		t.Fatal(e)
	}
	return ticket
}
func finish(t *testing.T, f *Flight, ticket Ticket, at time.Duration, outcome estimate.Outcome) {
	t.Helper()
	if e := f.Finish(ticket, at, outcome); e != nil {
		t.Fatal(e)
	}
}
func tick(t *testing.T, f *Flight, now time.Duration) Plan {
	t.Helper()
	p, e := f.Tick(1, now)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestPressureDrainsOnlyAffectedDirection(t *testing.T) {
	f := controller(t)
	var pending [4]Ticket
	for i := range pending {
		pending[i] = begin(t, f, up, 0)
	}
	other := begin(t, f, down, 0)
	finish(t, f, other, 150*ms, estimate.Measured)
	p := tick(t, f, 250*ms)
	a, b := p.Directions[up], p.Directions[down]
	if p.Revision != 1 || a.InFlight != 4096 || a.Limit != 2048 || a.Overdue != 4 || a.Reason != Protect || b.Limit != 4096 || b.Reason != Hold || b.VerifiedBytes != 1024 {
		t.Fatal(p)
	}
	if _, e := f.Begin(1, up, 0, 1, 250*ms); e != ErrBusy {
		t.Fatal(e)
	}
	p = tick(t, f, 500*ms)
	if p.Directions[up].Limit != 2048 || p.Directions[up].NewPressure != 0 {
		t.Fatal(p)
	}
	for i, k := range pending {
		finish(t, f, k, 510*ms, estimate.Outcome(i%3))
	}
	p = tick(t, f, 750*ms)
	a = p.Directions[up]
	if a.Limit != 2048 || a.InFlight != 0 || a.NewPressure != 0 || a.VerifiedBytes != 2048 || a.Timeouts != 1 || a.Ambiguous != 1 || a.Late != 2 {
		t.Fatal(p)
	}
}

func TestRecoveryRequiresFreshSustainedDemand(t *testing.T) {
	f := controller(t)
	for i := 0; i < 2; i++ {
		k := begin(t, f, down, time.Duration(i)*MinTick)
		finish(t, f, k, time.Duration(i)*MinTick+220*ms, estimate.Measured)
		p := tick(t, f, time.Duration(i+1)*MinTick)
		if p.Directions[down].Limit != 4096>>i {
			t.Fatal(p)
		}
	}
	now := 500 * ms
	for i := 0; i < 12; i++ {
		x, y := begin(t, f, down, now), begin(t, f, down, now)
		if i != 3 {
			if _, e := f.Begin(1, down, 1, 1, now); e != ErrBusy {
				t.Fatal(e)
			}
		}
		finish(t, f, x, now+120*ms, estimate.Measured)
		finish(t, f, y, now+140*ms, estimate.Measured)
		now += MinTick
		if i == 7 {
			now += MaxTick
		}
		p := tick(t, f, now)
		d := p.Directions[down]
		if i == 7 && d.Reason != Gap || i < 11 && d.Limit != 2048 || i == 11 && (d.Reason != Recover || d.Limit != 3072) {
			t.Fatalf("tick %d %+v", i, d)
		}
	}
}

func TestTicketOwnershipAndClock(t *testing.T) {
	f := controller(t)
	k := begin(t, f, up, ms)
	if controller(t).Finish(k, 2*ms, estimate.Measured) != ErrTicket || f.Finish(Ticket{}, ms, estimate.Timeout) != ErrTicket {
		t.Fatal("foreign ticket")
	}
	if f.Finish(k, ms, estimate.Measured) != ErrInput || f.Finish(k, 0, estimate.Timeout) != ErrInput || f.Finish(k, ms, 99) != ErrInput {
		t.Fatal("invalid callback")
	}
	finish(t, f, k, 2*ms, estimate.Measured)
	replacement := begin(t, f, up, 2*ms)
	if f.Finish(k, 3*ms, estimate.Ambiguous) != ErrTicket {
		t.Fatal("replacement settled by old completion")
	}
	for _, bad := range []struct {
		dir  estimate.Direction
		path int
		n    uint64
		at   time.Duration
	}{{2, 0, 1, 2 * ms}, {up, 2, 1, 2 * ms}, {up, -1, 1, 2 * ms}, {up, 0, 1025, 2 * ms}, {up, 0, 0, 2 * ms}, {up, 0, 1, ms}} {
		if _, e := f.Begin(1, bad.dir, bad.path, bad.n, bad.at); e != ErrInput {
			t.Fatal(bad, e)
		}
	}
	if _, e := f.Begin(2, up, 0, 1, time.Hour); e != ErrEpoch {
		t.Fatal(e)
	}
	if _, e := f.Tick(2, time.Hour); e != ErrEpoch {
		t.Fatal(e)
	}
	if _, e := f.Tick(1, 100*ms); e != ErrInput {
		t.Fatal(e)
	}
	finish(t, f, replacement, 4*ms, estimate.Measured)
	p := tick(t, f, MinTick)
	if p.Directions[up].VerifiedBytes != 2048 || p.Directions[up].InFlight != 0 || p.Revision != 1 {
		t.Fatal(p)
	}
}

func TestAccountBoundAndIsolatedSpikes(t *testing.T) {
	f := controller(t)
	for i := 0; i < 2; i++ {
		now := time.Duration(i) * MinTick
		var tasks [slots]Ticket
		for j := range tasks {
			var e error
			tasks[j], e = f.Begin(1, up, 0, 1, now)
			if e != nil {
				t.Fatal(e)
			}
		}
		if _, e := f.Begin(1, up, 0, 1, now); e != ErrBusy {
			t.Fatal(e)
		}
		another, e := f.Begin(1, up, 1, 1, now)
		if e != nil {
			t.Fatal(e)
		}
		for _, task := range tasks {
			finish(t, f, task, now+100*ms, estimate.Measured)
		}
		finish(t, f, another, now+220*ms, estimate.Measured)
		d := tick(t, f, now+MinTick).Directions[up]
		if d.Late != 1 || d.Limited || d.Reason != Hold || d.Limit != 4096 {
			t.Fatal(d)
		}
	}
}

func TestConfigBounds(t *testing.T) {
	for _, c := range []Config{{}, {21, 1, 2, ms}, {1, 0, 1, ms}, {1, 2, 1, ms}, {1, 1, 17, ms}, {1, 1, 1, 0}, {1, 1, 1, time.Hour}, {1, 1 << 30, 1 << 30, ms}} {
		if _, e := NewFlight(1, 0, c); e != ErrInput {
			t.Fatal(c, e)
		}
	}
}
func TestFlightHotPathAllocation(t *testing.T) {
	f := controller(t)
	var now time.Duration
	if got := testing.AllocsPerRun(1000, func() {
		k, e := f.Begin(1, down, 0, 100, now)
		if e != nil || f.Finish(k, now+ms, estimate.Measured) != nil {
			panic("observation failed")
		}
		now += MinTick
		if _, e = f.Tick(1, now); e != nil {
			panic(e)
		}
	}); got != 0 {
		t.Fatalf("%v allocations", got)
	}
}

func TestOnlyOnTimeProgressCanRestoreBudget(t *testing.T) {
	// Completions already counted as overdue cannot create new pressure,
	// but neither can they establish recovery.
	l := lane{limit: 2048}
	cfg := Config{Accounts: 2, Unit: 1024, Ceiling: 4096, Target: 200 * ms}
	for i := 0; i < 8; i++ {
		if l.decide(Sample{Verified: 4, Late: 4, Limited: true}, MinTick, cfg) != Hold {
			t.Fatal("late recovery")
		}
	}
	for i := 0; i < 2; i++ {
		l.decide(Sample{Verified: 4, VerifiedBytes: 4096, Overdue: 1, Limited: true}, MinTick, cfg)
	}
	if l.limit != 3072 {
		t.Fatal("one stalled completion froze healthy paths", l.limit)
	}
}

func TestPressureKeepsRecentServiceAndBoundedReserve(t *testing.T) {
	cfg := Config{Accounts: 8, Unit: 16 << 10, Ceiling: 256 << 10, Target: 200 * ms}
	l := lane{limit: cfg.Ceiling}
	s := Sample{Verified: 13, VerifiedBytes: 200 << 10, Late: 13, NewPressure: 13}
	if l.decide(s, MinTick, cfg) != Protect || l.limit != 144<<10 {
		t.Fatal(l.limit)
	}
	for i := 0; i < 4; i++ {
		l.decide(Sample{Timeouts: 4, NewPressure: 4}, MinTick, cfg)
	}
	if l.limit != 64<<10 {
		t.Fatal(l.limit)
	}
}

func TestLittleLatencyHeadroomPreventsGrowthWithoutCut(t *testing.T) {
	f := controller(t)
	f.lanes[up].limit = 2048
	for i := 0; i < 8; i++ {
		now := time.Duration(i) * MinTick
		k, j := begin(t, f, up, now), begin(t, f, up, now)
		if _, e := f.Begin(1, up, 1, 1, now); e != ErrBusy {
			t.Fatal(e)
		}
		finish(t, f, k, now+150*ms, estimate.Measured)
		finish(t, f, j, now+185*ms, estimate.Measured)
		d := tick(t, f, now+MinTick).Directions[up]
		if !d.NearLimit || d.Late != 0 || d.NewPressure != 0 || d.Reason != Hold || d.Limit != 2048 {
			t.Fatal(d)
		}
	}
}

func TestSustainedNearTargetLimitsExposure(t *testing.T) {
	// All four completions are on time, but three consume nearly the
	// entire target. A gap must break the consecutive-window requirement.
	f, err := NewFlight(1, 0, Config{Accounts: 4, Unit: 16384, Ceiling: 16 * 16384, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	var now time.Duration
	for i := 0; i < 8; i++ {
		var jobs [4]Ticket
		for n := range jobs {
			jobs[n], err = f.Begin(1, down, n, 16384, now)
			if err != nil {
				t.Fatal(err)
			}
		}
		finish(t, f, jobs[0], now+100*ms, estimate.Measured)
		for _, j := range jobs[1:] {
			finish(t, f, j, now+190*ms, estimate.Measured)
		}
		now += MinTick
		if i == 1 {
			now += MaxTick
		}
		p := tick(t, f, now)
		r := p.Directions[down]
		if r.Late != 0 || r.NewPressure != 0 || p.Directions[up].Limit != 16*16384 {
			t.Fatal(p)
		}
		if i < 3 && r.Limit != 16*16384 || i == 3 && (r.Reason != Protect || r.Limit != 12*16384) || i >= 5 && r.Limit != 10*16384 {
			t.Fatalf("tick %d %+v", i, r)
		}
	}
}

func TestOldOverdueWorkNeedsFreshProgress(t *testing.T) {
	cfg := Config{Accounts: 4, Unit: 1024, Ceiling: 16 * 1024, Target: 200 * ms}
	l := lane{limit: 4096}
	s := Sample{Overdue: 2, Verified: 3, VerifiedBytes: 3072, Limited: true}
	for i := 0; i < 5; i++ {
		if l.decide(s, MinTick, cfg) != Hold {
			t.Fatal("insufficient progress")
		}
	}
	s.Verified, s.VerifiedBytes = 4, 4096
	for i := 0; i < 2; i++ {
		l.decide(s, MinTick, cfg)
	}
	if l.limit != 6144 {
		t.Fatal("recovered paths still blocked by stale work", l.limit)
	}
}
