package conductor

import (
	"math/bits"
	"testing"
)

func TestQueuedFirstGrants(t *testing.T) {
	for _, queued := range []bool{false, true} {
		b := testBudget(15, 1)
		b.Sockets = 23
		build := NewProfile
		if queued {
			build = NewQueuedProfile
		}
		p, err := build(b)
		if err != nil {
			t.Fatal(err)
		}
		var d ProfileDemand
		var service [20]int
		for i := range service {
			d[i] = testDemand(i%5, 8, 0x7fff)
		}
		var retiring [5]AccountOwner
		for round := range 40 {
			updateProfile(t, p, d)
			plan := p.view.Plan
			checkAccounts(t, b, d, plan)
			for _, h := range retiring {
				if round > 0 && (!p.Retiring(h) || p.Verified(h) != ErrRevision || p.Joined(h) != nil || p.Joined(h) != ErrRevision) {
					t.Fatal("stale owner or join", round)
				}
			}
			var counts [5]int
			for i := range service {
				if a := plan.Granted(i); a != 0 {
					if a.Count() != 1 {
						t.Fatal("additional grant before first", i)
					}
					h := reserve(t, p, i, bits.TrailingZeros32(uint32(a)))
					if p.Verified(h) != nil {
						t.Fatal("verify")
					}
					retiring[d[i].User] = h
					counts[d[i].User]++
					service[i]++
				}
			}
			if counts != [5]int{1, 1, 1, 1, 1} || p.view.Sockets != 20 {
				t.Fatal("unfair plan", counts)
			}
			for range 3 {
				updateProfile(t, p, d)
				if p.view.Plan != plan || p.view.Draining != (Assignments{}) {
					t.Fatal("unstable grant", round)
				}
			}
			for _, h := range retiring {
				d[h.device].Generation++
			}
		}
		t.Log("queued", queued, "served", service)
		for i, n := range service {
			want := 10
			if !queued {
				want = 0
				if i < 5 {
					want = 40
				}
			}
			if n != want {
				t.Fatal("unexpected device service", i, n, want)
			}
		}
		updateProfile(t, p, ProfileDemand{})
		for _, h := range retiring {
			if p.Joined(h) != nil {
				t.Fatal("final join")
			}
		}
		if p.view.Sockets != 0 {
			t.Fatal("overcharge")
		}
	}
}

func TestQueuedFirstGrantFences(t *testing.T) {
	if p, err := NewQueuedProfile(ProfileBudget{}); p != nil || err != ErrBudget {
		t.Fatal("invalid budget")
	}
	p, err := NewQueuedProfile(testBudget(1, 1))
	if err != nil {
		t.Fatal(err)
	}
	var d ProfileDemand
	d[3], d[4] = testDemand(0, 1, 1), testDemand(1, 1, 1)
	updateProfile(t, p, d)
	h := reserve(t, p, 3, 0)
	if p.Verified(h) != nil {
		t.Fatal("initial grant")
	}
	d[0] = testDemand(1, 1, 1)
	updateProfile(t, p, d)
	if p.Retiring(h) || p.queue[4] == 0 || p.queue[4] >= p.queue[0] {
		t.Fatal("younger request displaced owner or waiter")
	}
	order, view := *p.queue, p.view
	if p.Reconcile(view.Revision-1, d, Assignments{}) != ErrRevision ||
		p.Reconcile(view.Revision, d, Assignments{1}) != ErrRevision || *p.queue != order || p.view != view {
		t.Fatal("failed plan affected waiting order")
	}
	d[3].Target = 0
	updateProfile(t, p, d)
	if !p.Retiring(h) || p.view.Plan.Granted(4) != 1 {
		t.Fatal("oldest eligible request missed vacancy")
	}
	if _, err := p.Reserve(p.Revision(), 4, 0); err != ErrBusy {
		t.Fatal("drain bypass", err)
	}
	if p.Joined(h) != nil {
		t.Fatal("drain")
	}
	next := reserve(t, p, 4, 0)
	if p.Failed(next) != nil {
		t.Fatal("failed activation")
	}
	updateProfile(t, p, d)
	if p.queue[4] != 0 || p.view.Plan.Granted(0) != 1 || p.Joined(next) != nil {
		t.Fatal("excluded grant retained wait priority")
	}
	if p.Reconcile(p.Revision(), d, Assignments{4: 1}) != nil || p.view.Plan.Granted(0) != 1 {
		t.Fatal("retry displaced reservation")
	}
	before := p.queue[4]
	d[4].Generation++
	updateProfile(t, p, d)
	if before == 0 || p.queue[4] <= before {
		t.Fatal("wait inherited across rebind")
	}
	d[4].Allowed = 0
	updateProfile(t, p, d)
	if p.queue[4] != 0 {
		t.Fatal("wait with no authority")
	}
	d[4].Allowed = 1
	p.view.Revision = ^uint64(0) - 1
	updateProfile(t, p, d)
	if p.queue[4] != ^uint64(0) || p.Reconcile(p.Revision(), d, Assignments{}) != ErrRevision {
		t.Fatal("revision wrap")
	}
}

func TestQueuedProfileCost(t *testing.T) {
	p, err := NewQueuedProfile(testBudget(15, 1))
	if err != nil {
		t.Fatal(err)
	}
	var d ProfileDemand
	for i := range 20 {
		d[i] = testDemand(i%5, 8, 0x7fff)
	}
	updateProfile(t, p, d)
	n := testing.AllocsPerRun(30, func() { err = p.Reconcile(p.Revision(), d, Assignments{}) })
	if n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func BenchmarkProfileFirstGrants(b *testing.B) {
	for _, cfg := range []struct {
		name  string
		build func(ProfileBudget) (*Profile, error)
	}{
		{"stable", NewProfile},
		{"queued", NewQueuedProfile},
	} {
		b.Run(cfg.name, func(b *testing.B) {
			budget := testBudget(15, 2)
			budget.Sockets = 43
			p, err := cfg.build(budget)
			if err != nil {
				b.Fatal(err)
			}
			var d ProfileDemand
			for i := range 20 {
				d[i] = testDemand(i%5, 8, 0x7fff)
				d[i].Share = true
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := p.Reconcile(p.Revision(), d, Assignments{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Reduced from seed 311413. Re-ranking the previous borrowers on an
// identical request used to drop device 2's only grant.
func TestQueuedUnchangedDemand(t *testing.T) {
	p, err := NewQueuedProfile(testBudget(3, 2))
	if err != nil {
		t.Fatal(err)
	}
	d := ProfileDemand{testDemand(1, 2, 6), testDemand(0, 2, 7), testDemand(0, 1, 4), testDemand(2, 2, 1), testDemand(0, 1, 7)}
	d[0].Share, d[2].Share, d[4].Share = true, true, true
	updateProfile(t, p, d)
	a := p.Snapshot()
	if a.Plan.Granted(2) != 4 {
		t.Fatal("missing first grant")
	}
	owner := reserve(t, p, 2, 2)
	if p.Verified(owner) != nil {
		t.Fatal("startup")
	}
	for range 3 {
		before, q := p.Snapshot(), *p.queue
		updateProfile(t, p, d)
		before.Revision++
		if p.Snapshot() != before || *p.queue != q || p.Retiring(owner) {
			t.Fatal("repeat displaced a live borrower")
		}
	}
	if p.Failed(owner) != nil {
		t.Fatal("failure")
	}
	updateProfile(t, p, d)
	if p.view.Plan.Granted(2) != 0 || !p.Retiring(owner) || p.view.Failed[2] != 4 {
		t.Fatal("unchanged input hid failure")
	}
	if p.Joined(owner) != nil || p.Reconcile(p.Revision(), d, Assignments{2: 4}) != nil || p.view.Failed[2] != 0 {
		t.Fatal("explicit retry ignored")
	}
}

func TestQueuedPreserveBorrower(t *testing.T) {
	p, err := NewQueuedProfile(testBudget(15, 2))
	if err != nil {
		t.Fatal(err)
	}
	var d ProfileDemand
	for i := range 20 {
		d[i] = testDemand(i%5, 8, 0x7fff)
		d[i].Share = true
	}
	updateProfile(t, p, d)
	var owners grantHarness
	var stats grantStats
	owners.settle(t, p, &stats)
	before := p.Snapshot()
	if before.Usable[0] != 3 || before.Usable[15] != 1<<10 {
		t.Fatal("unexpected initial allocation")
	}
	if err := p.Failed(owners.owners[0][0]); err != nil {
		t.Fatal(err)
	}
	updateProfile(t, p, d)
	checkAccounts(t, p.budget, d, p.view.Plan)
	if p.view.Draining != (Assignments{1}) || p.view.Usable[15] != before.Usable[15] ||
		p.view.Plan.Granted(15) != 1|(1<<10) || p.view.Plan.Granted(0) != 2 {
		t.Fatal("retired another device", p.view.Plan.Primary[:20], p.view.Plan.Extra[:20], p.view.Draining[:20])
	}
	owners.settle(t, p, &stats)
	if stats.starts != 31 || stats.joins != 1 || p.Snapshot().Sockets != 120 {
		t.Fatal("extra churn", stats)
	}
	for i := range 20 {
		if p.view.Usable[i] == 0 {
			t.Fatal("lost device", i)
		}
	}
	updateProfile(t, p, ProfileDemand{})
	owners.settle(t, p, &stats)
	if stats.starts != stats.joins {
		t.Fatal("leaked roles")
	}
}

// These additional turnover sequences include the live borrower displaced
// by a repeated input at PCG (311413, 18), decision index 451. Keep the
// existing comparative campaign and its coverage gates independent.
func TestQueuedAdditionalTurnover(t *testing.T) {
	if testing.Short() {
		t.Skip("extended turnover campaign")
	}
	for _, key := range []uint64{611209, 311413, 890117} {
		stats := exerciseGrants(t, NewQueuedProfile, key, 24, 1500, 6, 24)
		t.Logf("key=%d decisions=36000 results=%+v", key, stats)
	}
}
