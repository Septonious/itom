package conductor

import (
	"math/rand/v2"
	"testing"
)

func testProfile(t *testing.T, b ProfileBudget, d ProfileDemand) *Profile {
	t.Helper()
	p, err := NewProfile(b)
	if err != nil {
		t.Fatal(err)
	}
	updateProfile(t, p, d)
	return p
}

func updateProfile(t *testing.T, p *Profile, d ProfileDemand) {
	t.Helper()
	if err := p.Reconcile(p.Revision(), d, Assignments{}); err != nil {
		t.Fatal(err)
	}
}

func reserve(t *testing.T, p *Profile, device, account int) AccountOwner {
	t.Helper()
	h, err := p.Reserve(p.Revision(), device, account)
	if err != nil {
		t.Fatal(device, account, err)
	}
	return h
}

func TestProfilePartialFailure(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 7)}
	p := testProfile(t, testBudget(3, 1), d)
	revision := p.Revision()
	a, b := reserve(t, p, 0, 0), reserve(t, p, 0, 1)
	if p.Verified(a) != nil || p.Verified(a) != ErrRevision || p.Joined(b) != ErrRevision {
		t.Fatal("work falsely completed")
	}
	if p.Failed(b) != nil || p.Failed(b) != ErrRevision || p.Verified(b) != ErrRevision {
		t.Fatal("failed writer still usable")
	}
	v := p.Snapshot()
	if v.Usable[0] != 1 || v.Starting[0] != 0 || v.Sockets != 8 || v.Draining[0] != 2 || v.Failed[0] != 2 {
		t.Fatal("partial plan")
	}
	if p.Reconcile(revision, d, Assignments{}) != ErrRevision || p.Reconcile(v.Revision, d, Assignments{2}) != ErrRevision ||
		p.Snapshot() != v {
		t.Fatal("published stale plan or retry before join")
	}
	updateProfile(t, p, d)
	if current := p.Snapshot(); current.Plan.Granted(0) != 5 {
		t.Fatal("failed mailbox unconditionally retried")
	}
	c := reserve(t, p, 0, 2)
	if p.Verified(c) != nil || p.Snapshot().Sockets != 12 || p.Retiring(a) || !p.Retiring(b) {
		t.Fatal("unrelated owner blocked")
	}
	if p.Joined(b) != nil || p.Joined(b) != ErrRevision || p.Snapshot().Sockets != 8 {
		t.Fatal("join accounting")
	}
	d[0].Target = 3
	updateProfile(t, p, d)
	if _, err := p.Reserve(p.Revision(), 0, 1); err != ErrBudget {
		t.Fatal("retry without owner approval")
	}
	if err := p.Reconcile(p.Revision(), d, Assignments{2}); err != nil {
		t.Fatal(err)
	}
	replacement := reserve(t, p, 0, 1)
	if p.Failed(b) != ErrRevision || p.Joined(b) != ErrRevision || p.Verified(replacement) != nil {
		t.Fatal("stale callback")
	}
	if p.Snapshot().Usable[0] != 7 || p.Snapshot().Sockets != 12 {
		t.Fatal("incomplete recovery")
	}
}

func TestProfileRotation(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 3)}
	p := testProfile(t, testBudget(4, 2), d)
	a, b := reserve(t, p, 0, 0), reserve(t, p, 0, 1)
	if p.Verified(a) != nil {
		t.Fatal("verify")
	}
	d[0].Generation++
	d[0].Allowed = 4
	d[1] = testDemand(1, 2, 9)
	updateProfile(t, p, d)
	if p.Snapshot().Usable[0] != 0 || !p.Retiring(a) || !p.Retiring(b) || p.Verified(b) != ErrRevision {
		t.Fatal("old generation accepted")
	}
	if _, err := p.Reserve(p.Revision(), 1, 0); err != ErrBusy {
		t.Fatal("mailbox reused before drain")
	}
	c := reserve(t, p, 1, 3)
	if p.Joined(a) != nil {
		t.Fatal("join")
	}
	if _, err := p.Reserve(p.Revision(), 0, 2); err != ErrBusy {
		t.Fatal("generation overlap")
	}
	_ = reserve(t, p, 1, 0)
	if p.Joined(b) != nil {
		t.Fatal("join")
	}
	replacement := reserve(t, p, 0, 2)
	if p.Verified(replacement) != nil || p.Verified(c) != nil {
		t.Fatal("unrelated owners fenced")
	}
	old := p.Snapshot()
	d[0].Generation--
	if p.Reconcile(p.Revision(), d, Assignments{}) != ErrEpoch || p.Snapshot() != old {
		t.Fatal("rollback")
	}
	d[0] = AccountDemand{}
	updateProfile(t, p, d)
	if p.Joined(replacement) != nil {
		t.Fatal("join on removal")
	}
	d[0] = testDemand(0, 1, 4)
	d[0].Generation = 2
	if p.Reconcile(p.Revision(), d, Assignments{}) != ErrEpoch {
		t.Fatal("disconnected generation resurrected")
	}
	d[0].Generation++
	updateProfile(t, p, d)
	rebound := reserve(t, p, 0, 2)
	if p.Joined(replacement) != ErrRevision || p.Failed(replacement) != ErrRevision || p.Verified(rebound) != nil {
		t.Fatal("stale close")
	}
}

func TestProfileBudgetAndForeignOwner(t *testing.T) {
	d := ProfileDemand{testDemand(0, 1, 1)}
	b := testBudget(2, 1)
	b.Sockets = 7
	p, q := testProfile(t, b, d), testProfile(t, b, d)
	r := p.Revision()
	h := reserve(t, p, 0, 0)
	z := reserve(t, q, 0, 0)
	if _, err := p.Reserve(r, 0, 0); err != ErrRevision {
		t.Fatal("stale grant")
	}
	for _, bad := range []AccountOwner{z, {}} {
		if !p.Retiring(bad) || p.Verified(bad) != ErrRevision || p.Failed(bad) != ErrRevision || p.Joined(bad) != ErrRevision {
			t.Fatal("foreign owner")
		}
	}
	d[0].User++
	before := p.Snapshot()
	if p.Reconcile(p.Revision(), d, Assignments{}) != ErrEpoch || p.Snapshot() != before {
		t.Fatal("device slot stolen")
	}
	d[0].User--
	d[0].Allowed = 2
	updateProfile(t, p, d)
	if _, err := p.Reserve(p.Revision(), 0, 1); err != ErrBusy {
		t.Fatal("oversubscribed during drain")
	}
	if p.Joined(h) != nil {
		t.Fatal("drain")
	}
	a := reserve(t, p, 0, 1)
	if p.Verified(a) != nil || p.Snapshot().Sockets != 4 {
		t.Fatal("replacement")
	}
}

func TestProfileRevisionExhaustion(t *testing.T) {
	p := testProfile(t, testBudget(1, 1), ProfileDemand{testDemand(0, 1, 1)})
	p.view.Revision = ^uint64(0) - 1
	h := reserve(t, p, 0, 0)
	if p.Verified(h) != ErrRevision || p.Failed(h) != nil || p.Joined(h) != nil ||
		p.Reconcile(p.Revision(), ProfileDemand{}, Assignments{}) != ErrRevision || p.Revision() != ^uint64(0) || p.Snapshot().Sockets != 0 {
		t.Fatal("version wrap or stranded worker")
	}
}

func TestProfileChurn(t *testing.T) {
	// Keep a separate list of starts and joins. Hold drains across
	// decisions, invalidate unverified workers and delay old callbacks.
	const devices, accounts = 20, 15
	b := testBudget(accounts, 3)
	b.Sockets = 119
	var d ProfileDemand
	for i := range devices {
		d[i] = testDemand(i%5, 8, 1<<accounts-1)
	}
	p := testProfile(t, b, d)
	r := rand.New(rand.NewPCG(106, 1))
	type live struct {
		h     AccountOwner
		gen   uint64
		ready bool
	}
	var running [devices][accounts]live
	var stale AccountOwner
	for step := range 3000 {
		i := r.IntN(devices)
		switch r.IntN(6) {
		case 0:
			d[i].Generation++
		case 1:
			d[i].Allowed = Accounts(r.Uint32() & (1<<accounts - 1))
		case 2:
			d[i].Target = r.IntN(accounts + 1)
		case 3:
			d[i].Share = !d[i].Share
		}
		var retry Assignments
		s := p.Snapshot()
		if d[i].Generation == s.Demand[i].Generation && step%7 == 0 {
			retry[i] = s.Failed[i] & d[i].Allowed &^ s.Draining[i]
		}
		if err := p.Reconcile(s.Revision, d, retry); err != nil {
			t.Fatal(err)
		}
		for j := range devices {
			a := r.IntN(accounts)
			w := &running[j][a]
			switch {
			case w.gen == 0:
				if h, err := p.Reserve(p.Revision(), j, a); err == nil {
					*w = live{h, d[j].Generation, false}
				} else if err != ErrBudget && err != ErrBusy {
					t.Fatal(err)
				}
			case p.Retiring(w.h):
				if p.Verified(w.h) != ErrRevision {
					t.Fatal("revived drain")
				}
				if r.IntN(3) != 0 {
					if p.Joined(w.h) != nil {
						t.Fatal("join")
					}
					stale = w.h
					*w = live{}
				}
			case r.IntN(10) == 0:
				if p.Failed(w.h) != nil {
					t.Fatal("fail")
				}
			case !w.ready:
				if p.Verified(w.h) != nil {
					t.Fatal("verify")
				}
				w.ready = true
			}
		}
		s = p.Snapshot()
		if p.Joined(stale) != ErrRevision || p.Verified(stale) != ErrRevision || p.Snapshot() != s {
			t.Fatal("old event changed state")
		}
		var counts [maxAccounts]int
		total := 0
		for j, group := range running {
			var mask, usable, starting Accounts
			var gen uint64
			for a, w := range group {
				if w.gen == 0 {
					continue
				}
				if gen != 0 && gen != w.gen {
					t.Fatal("mixed generation")
				}
				gen = w.gen
				counts[a] += 4
				total += 4
				mask |= 1 << a
				if !p.Retiring(w.h) {
					if gen != d[j].Generation || (s.Plan.Granted(j)&d[j].Allowed)&(1<<a) == 0 {
						t.Fatal("unowned worker")
					}
					if w.ready {
						usable |= 1 << a
					} else {
						starting |= 1 << a
					}
				}
			}
			if s.Usable[j] != usable || s.Starting[j] != starting || s.Draining[j] != mask&^(usable|starting) {
				t.Fatal("worker mismatch", step)
			}
		}
		if s.Sockets != total || counts != s.PerAccount || total > b.Sockets {
			t.Fatal("device budget", step)
		}
		for a, n := range counts {
			if n > b.PerAccount[a] {
				t.Fatal("account budget", step)
			}
		}
	}
	updateProfile(t, p, ProfileDemand{})
	for _, group := range running {
		for _, w := range group {
			if w.gen != 0 && p.Joined(w.h) != nil {
				t.Fatal("final join")
			}
		}
	}
	if p.Snapshot().Sockets != 0 {
		t.Fatal("leaked sockets")
	}
}
