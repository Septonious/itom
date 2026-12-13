package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

func writerFlight(t *testing.T, accounts int) *Flight {
	t.Helper()
	f, err := NewWriterFlight(1, 0, Config{Accounts: accounts, Unit: 1024, Ceiling: uint64(accounts * slots * 1024), Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func activeWriter(t *testing.T, f *Flight, d estimate.Direction, p int) *Writer {
	t.Helper()
	w, err := f.BindWriter(1, d, p, f.last)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.SetReady(true, f.last); err != nil {
		t.Fatal(err)
	}
	return w
}

func writerGrant(t *testing.T, f *Flight, d estimate.Direction, want int, at time.Duration) Ticket {
	t.Helper()
	k, retry, err := f.BeginAvailable(1, d, 0, 64, at)
	if err != nil || retry != 0 || k.Path() != want {
		t.Fatalf("path %d, want %d, retry %v err %v", k.Path(), want, retry, err)
	}
	return k
}

func TestWriterIndependentOccupancy(t *testing.T) {
	f := writerFlight(t, 2)
	cold, err := f.BindWriter(1, up, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, retry, err := f.BeginAvailable(1, up, 0, 64, 0); err != ErrBusy || retry != 0 {
		t.Fatal("cold writer admitted")
	}
	activeWriter(t, f, up, 1)
	a := writerGrant(t, f, up, 1, 0)
	if err = cold.SetReady(true, 0); err != nil {
		t.Fatal(err)
	}
	b := writerGrant(t, f, up, 0, 0)
	activeWriter(t, f, down, 0)
	c := writerGrant(t, f, down, 0, 0)
	finish(t, f, a, ms, estimate.Measured)
	if _, retry, err := f.BeginAvailable(1, up, 0, 64, ms); err != ErrBusy || retry != 0 {
		t.Fatal("receipt released command")
	}
	if err = f.WriterDone(b, true, 2*ms); err != nil {
		t.Fatal(err)
	}
	next := writerGrant(t, f, up, 0, 2*ms)
	if err = f.WriterDone(b, true, 3*ms); err != ErrTicket {
		t.Fatal("duplicate completion freed new command")
	}
	if f.last != 2*ms || f.lanes[up].used != 128 || f.lanes[down].used != 64 {
		t.Fatal("clock or budget changed")
	}
	if err = f.WriterDone(next, true, ms); err != ErrInput {
		t.Fatal("clock regressed")
	}
	for _, k := range []Ticket{a, next, c} {
		if err = f.WriterDone(k, true, 3*ms); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []Ticket{b, next, c} {
		finish(t, f, k, 4*ms, estimate.Measured)
	}
	p := tick(t, f, MinTick)
	if p.Directions[up].Verified != 3 || p.Directions[down].Verified != 1 || p.Directions[up].InFlight != 0 {
		t.Fatal(p)
	}
}

func TestWriterDrainAndRebind(t *testing.T) {
	for _, commandFirst := range []bool{false, true} {
		f := writerFlight(t, 1)
		w := activeWriter(t, f, up, 0)
		k := writerGrant(t, f, up, 0, 0)
		if err := w.Retire(ms); err != nil {
			t.Fatal(err)
		}
		done := func() {
			if err := f.WriterDone(k, true, ms); err != nil {
				t.Fatal(err)
			}
		}
		expire := func() { finish(t, f, k, ms, estimate.Timeout) }
		if commandFirst {
			done()
		} else {
			expire()
		}
		if _, err := f.BindWriter(1, up, 0, ms); err != ErrBusy {
			t.Fatal("replaced active owner")
		}
		if commandFirst {
			expire()
		} else {
			done()
		}
		newWriter := activeWriter(t, f, up, 0)
		if w.SetReady(true, ms) != ErrWriter || w.Retire(ms) != ErrWriter {
			t.Fatal("stale handle")
		}
		current := writerGrant(t, f, up, 0, ms)
		if f.WriterDone(k, true, ms) != ErrTicket || f.Finish(k, ms, estimate.Timeout) != ErrTicket {
			t.Fatal("late callback")
		}
		if f.WriterDone(current, false, ms) != nil || newWriter.SetReady(true, ms) != ErrWriter {
			t.Fatal("fault did not retire owner")
		}
		if _, err := f.BindWriter(1, up, 0, ms); err != ErrBusy {
			t.Fatal("abandoned ticket")
		}
		finish(t, f, current, 2*ms, estimate.Ambiguous)
		activeWriter(t, f, up, 0)
	}
}

func TestWriterBoundsAndPacing(t *testing.T) {
	f := writerFlight(t, 2)
	if _, err := NewWriterFlight(0, 0, f.cfg); err != ErrInput {
		t.Fatal(err)
	}
	if _, err := f.BindWriter(2, up, 0, 0); err != ErrEpoch {
		t.Fatal(err)
	}
	if _, err := f.BindWriter(1, up, 2, 0); err != ErrInput {
		t.Fatal(err)
	}
	if _, _, err := f.BeginAvailable(1, up, 0, 1025, 0); err != ErrInput {
		t.Fatal(err)
	}
	if _, _, err := f.BeginAvailable(2, up, 0, 1, 0); err != ErrEpoch {
		t.Fatal(err)
	}
	if _, err := f.Begin(1, up, 0, 1, 0); err != ErrWriter {
		t.Fatal("unpaced bypass")
	}
	if _, _, err := f.BeginPaced(1, up, 0, 1, 0); err != ErrWriter {
		t.Fatal("direct bypass")
	}
	a := activeWriter(t, f, up, 0)
	b := activeWriter(t, f, up, 1)
	for i := range slots {
		k := writerGrant(t, f, up, 0, 0)
		if err := f.WriterDone(k, true, 0); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, when, err := f.BeginAvailable(1, up, 0, 1, 0); err != ErrBusy || when <= 0 || b.command != 0 {
		t.Fatal("global pacing bypass or leaked reservation")
	}
	k := writerGrant(t, f, up, 1, 6*ms)
	if err := b.SetReady(false, 6*ms); err != nil {
		t.Fatal(err)
	}
	if err := f.WriterDone(k, true, 6*ms); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.BeginAvailable(1, up, 0, 1, 7*ms); err != ErrBusy {
		t.Fatal("full or paused path reused")
	}
	if a.SetReady(false, 5*ms) != ErrInput || !a.ready || b.ready {
		t.Fatal("stale clock or pause lost")
	}
	foreign := writerFlight(t, 2)
	if foreign.WriterDone(k, true, 7*ms) != ErrTicket {
		t.Fatal("foreign completion accepted")
	}
}

func TestWriterHotPathAllocation(t *testing.T) {
	f := writerFlight(t, 8)
	activeWriter(t, f, up, 7)
	var at time.Duration
	if n := testing.AllocsPerRun(1000, func() {
		at += 10 * ms
		k, _, err := f.BeginAvailable(1, up, 0, 64, at)
		if err != nil || k.Path() != 7 || f.WriterDone(k, true, at) != nil || f.Finish(k, at+ms, estimate.Measured) != nil {
			t.Fatal("cycle failed")
		}
	}); n != 0 {
		t.Fatalf("allocations per cycle %v", n)
	}
}

func TestWriterPacingGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(*lane, *Writer)
		want   time.Duration
	}{
		{"clean", func(*lane, *Writer) {}, 2 * MinTick},
		{"longer existing gap preference", func(l *lane, _ *Writer) { l.burst = time.Second }, time.Second},
		{"maintenance", func(_ *lane, w *Writer) { w.ready = false }, 0},
		{"sparse", func(l *lane, _ *Writer) { l.sample.VerifiedBytes-- }, 0},
		{"cold", func(l *lane, _ *Writer) { l.paceRTT = 0 }, 0},
		{"cut", func(l *lane, _ *Writer) { l.limit-- }, 0},
		{"raised floor", func(l *lane, _ *Writer) { l.threshold++ }, 0},
		{"near target", func(l *lane, _ *Writer) { l.sample.NearLimit = true }, 0},
		{"late", func(l *lane, _ *Writer) { l.sample.Late++ }, 0},
		{"timeout", func(l *lane, _ *Writer) { l.sample.Timeouts++ }, 0},
		{"ambiguous", func(l *lane, _ *Writer) { l.sample.Ambiguous++ }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := writerFlight(t, 2)
			activeWriter(t, f, up, 0)
			second := activeWriter(t, f, up, 1)
			writerGrant(t, f, up, 0, 0)
			writerGrant(t, f, up, 1, 0)
			l := &f.lanes[up]
			l.sample = Sample{VerifiedBytes: l.limit / 2, Verified: 16}
			l.paceRTT = 150 * ms
			tc.modify(l, second)
			before := *l
			if _, retry, err := f.BeginAvailable(1, up, 0, 64, ms); err != ErrBusy || retry != 0 {
				t.Fatal("granted busy owner")
			}
			before.blocked = true
			before.burst = tc.want
			if *l != before || f.lanes[down].burst != 0 {
				t.Fatalf("unexpected pacing preference %v", l.burst)
			}
			if tc.name == "clean" {
				l.ageBurst(l.sample, MinTick)
				if l.burst != MinTick {
					t.Fatal(l.burst)
				}
				l.ageBurst(l.sample, MinTick)
				if l.burst != 0 {
					t.Fatal("stale preference")
				}
			}
		})
	}
}
