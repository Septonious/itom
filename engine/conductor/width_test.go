package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// Receipt pressure is per usable direction. Fifteen configured accounts
// must not buy the exposure of fifteen paths when only four are verified.
func TestDevicePressureWidth(t *testing.T) {
	const unit = 64 << 10
	d := ProfileDemand{testDemand(0, 4, 0x7fff)}
	p := testProfile(t, testBudget(15, 1), d)
	f, err := p.Attach(p.Revision(), 0, 0, Config{Accounts: 15, Unit: unit, Ceiling: 4 << 20, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	var owners [4]AccountOwner
	for i := range owners {
		owners[i] = reserve(t, p, 0, i)
		pair := verifiedPair(t, p, f, owners[i])
		if i >= 2 && pair[estimate.Download].SetReady(false, 0) != nil {
			t.Fatal("maintenance")
		}
	}
	const period = 500 * time.Millisecond
	var last Plan
	for step := range 3 {
		base := time.Duration(step) * period
		var tickets [2][4]Ticket
		for path := range 4 {
			for j, n := range [2]int{4, 2} {
				if path >= n {
					continue
				}
				k, _, err := f.BeginAvailable(1, estimate.Direction(j), path, unit, base+time.Duration(path)*30*ms)
				if err != nil || k.Path() != path {
					t.Fatal("admission", step, path, err)
				}
				tickets[j][path] = k
			}
		}
		for path := range 4 {
			for j, n := range [2]int{4, 2} {
				if path >= n {
					continue
				}
				at := base + 250*ms + time.Duration(path)*30*ms
				k := tickets[j][path]
				if f.Finish(k, at, estimate.Measured) != nil || f.WriterDone(k, true, at) != nil {
					t.Fatal("settlement")
				}
			}
		}
		last, err = f.Tick(1, base+period)
		if err != nil {
			t.Fatal(err)
		}
	}
	for j, n := range [2]int{4, 2} {
		v := last.Directions[j]
		want := uint64(3 * n * unit / 2)
		if v.PressureAt <= 300*ms || v.Limit != want {
			t.Errorf("direction %d, %d active, credit %d want %d, threshold %v", j, n, v.Limit, want, v.PressureAt)
		}
	}
	// Admissions on the departing high IDs must still be charged and
	// observed, even when they outnumber the remaining ready writers.
	at := last.At
	var open [3]Ticket
	for i := range open {
		now := at + time.Duration(i)*60*ms
		k, _, err := f.BeginAvailable(1, estimate.Upload, i+1, unit, now)
		if err != nil || k.Path() != i+1 || f.WriterDone(k, true, now) != nil {
			t.Fatal("command", err)
		}
		open[i] = k
	}
	d[0].Allowed = 1
	updateProfile(t, p, d)
	next, err := f.Tick(1, at+period)
	lane := next.Directions[0]
	if err != nil || lane.NewPressure != 3 || lane.Overdue != 3 || lane.InFlight != 3*unit || lane.Limit != 3*unit/2 {
		t.Fatalf("drain lost pressure or debt: %+v, %v", lane, err)
	}
	if _, _, err := f.BeginAvailable(1, estimate.Upload, 0, 1, next.At); err != ErrBusy {
		t.Fatal("spent shrinking window", err)
	}
	for i, k := range open {
		h := owners[i+1]
		if p.Joined(h) != ErrBusy || f.Finish(k, next.At, estimate.Measured) != nil || p.Joined(h) != nil {
			t.Fatal("drain", i)
		}
	}
	if p.Snapshot().Sockets != RolesPerAccount {
		t.Fatal("socket debt")
	}
	k, _, err := f.BeginAvailable(1, estimate.Upload, 0, unit, next.At)
	if err != nil || k.Path() != 0 || f.WriterDone(k, true, next.At) != nil || f.Finish(k, next.At+ms, estimate.Measured) != nil {
		t.Fatal("survivor", err)
	}
}

// Dense and sparse writer IDs should give the same admission and recovery
// trace even while account 15 carries the oldest outstanding receipt.
func TestDeviceSparseRecovery(t *testing.T) {
	const unit = 16 << 10
	const total = 15
	for _, n := range []int{1, 2, 4, 8} {
		first := total - n
		d := ProfileDemand{testDemand(0, n, ((1<<n)-1)<<first)}
		p := testProfile(t, testBudget(total, 1), d)
		cfg := Config{Accounts: total, Unit: unit, Ceiling: 16 * unit, Target: 200 * ms}
		sparse, err := p.Attach(p.Revision(), 0, 0, cfg)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Accounts = n
		fixed, err := NewWriterFlight(1, 0, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for i := range n {
			verifiedPair(t, p, sparse, reserve(t, p, 0, first+i))
			w, err := fixed.BindWriter(1, estimate.Upload, i, 0)
			if err != nil || w.SetReady(true, 0) != nil {
				t.Fatal("fixed writer", err)
			}
		}
		type receipt struct {
			at   time.Duration
			a, b Ticket
		}
		var open []receipt
		var count, recovering int
		low := uint64(cfg.Ceiling)
		var last Decision
		for now := time.Duration(0); now <= 12*time.Second; now += ms {
			pending := open[:0]
			for _, r := range open {
				if now < r.at {
					pending = append(pending, r)
					continue
				}
				if sparse.Finish(r.a, now, estimate.Measured) != nil || fixed.Finish(r.b, now, estimate.Measured) != nil {
					t.Fatal("receipt")
				}
			}
			open = pending
			if now > 0 && now%MinTick == 0 {
				a, ea := sparse.Tick(1, now)
				b, eb := fixed.Tick(1, now)
				last = a.Directions[0]
				if ea != nil || eb != nil || last != b.Directions[0] {
					t.Fatalf("n=%d at %v, %+v vs %+v", n, now, last, b.Directions[0])
				}
				low = min(low, last.Limit)
				if last.Reason == Recover {
					recovering++
				}
			}
			if now >= 11*time.Second {
				continue
			}
			// A 1 ms command and a later, independently verified receipt.
			path := n - 1 - count%n
			a, ta, ea := sparse.BeginAvailable(1, estimate.Upload, path+first, unit, now)
			b, tb, eb := fixed.BeginAvailable(1, estimate.Upload, path, unit, now)
			if ea != eb || ta != tb || (ea != nil && ea != ErrBusy) {
				t.Fatal("different admission", n, now, ea, eb, ta, tb)
			}
			if ea != nil {
				continue
			}
			if a.Path() != b.Path()+first || sparse.WriterDone(a, true, now+ms) != nil || fixed.WriterDone(b, true, now+ms) != nil {
				t.Fatal("command")
			}
			delay := 120 * ms
			if now >= time.Second && now < 4*time.Second {
				delay = 280 * ms
			}
			open = append(open, receipt{now + delay, a, b})
			count++
		}
		if len(open) != 0 || low >= cfg.Ceiling || last.InFlight != 0 || last.Limit != cfg.Ceiling || recovering == 0 {
			t.Errorf("n=%d low=%d recovery=%d final=%+v", n, low, recovering, last)
		}
	}
}
