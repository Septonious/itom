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
