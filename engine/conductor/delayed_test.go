package conductor

import (
	"context"
	"errors"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"itom.local/engine/session"
)

const (
	setupDevices  = 20
	setupAccounts = 15
)

type delayedGrant struct {
	h              AccountOwner
	lease          *session.AccountLease
	openAt, joinAt int
	ready          bool
}

type setupStats struct {
	started, opened, failed, interrupted, joined int
	grants, devices, waiting, longest            int
}

// All times are scheduler turns, not milliseconds. Lease acquisition,
// callbacks, verification gates, both writer bindings and joins are real
// local objects. No sockets or mailbox traffic are used by this model.
type delayedSetup struct {
	p      *Profile
	life   [setupDevices]*session.Lifecycle
	flight [setupDevices]*Flight
	slots  [setupDevices][setupAccounts]delayedGrant
	wait   [setupDevices]int
	stats  setupStats
}

func (s *delayedSetup) advance(t *testing.T, step int) {
	t.Helper()
	for i := range s.slots {
		for a := range s.slots[i] {
			x := &s.slots[i][a]
			if x.lease == nil {
				continue
			}
			if s.p.Retiring(x.h) {
				if x.joinAt == 0 {
					x.lease.Stop()
					x.joinAt = step + 1 + (i+a)%3
					if !x.ready {
						s.stats.interrupted++
					}
				}
				if s.life[i].CurrentAccount(x.lease) || s.p.Verified(x.h) != ErrRevision {
					t.Fatal("revived drain")
				}
				if step >= x.joinAt {
					x.lease.Release()
					if s.p.Joined(x.h) != nil || s.p.Joined(x.h) != ErrRevision {
						t.Fatal("join")
					}
					s.stats.joined++
					*x = delayedGrant{}
				}
				continue
			}
			if x.ready || step < x.openAt {
				continue
			}
			// This fault depends only on path and simulated time.
			fault := (step+3*a)%17 == 0
			err := x.lease.StartRoles(1, func(_ context.Context, role session.Role) error {
				if fault && role == session.DataReader {
					return session.ErrOwner
				}
				return nil
			})
			if fault {
				if !errors.Is(err, session.ErrOwner) || s.p.Failed(x.h) != nil || s.life[i].CurrentAccount(x.lease) {
					t.Fatal("failed setup still live", err)
				}
				x.joinAt = step + 1 + (i+a)%3
				s.stats.failed++
				continue
			}
			if err != nil || !s.life[i].CurrentAccount(x.lease) {
				t.Fatal("lost lease", err)
			}
			verifiedPair(t, s.p, s.flight[i], x.h)
			x.ready = true
			s.stats.opened++
		}
	}
}

func (s *delayedSetup) start(t *testing.T, step, limit int) {
	t.Helper()
	for {
		next, err := s.p.ReserveNext(s.p.Revision(), limit)
		if err == ErrBusy {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		i, a := next.Device, next.Account
		g, err := s.life[i].AcquireAccount(1, strconv.Itoa(a))
		if err != nil || s.slots[i][a].lease != nil {
			t.Fatal("duplicate reservation", err)
		}
		delay := 1 + (i+a)%3
		if (step+5*a)%13 == 0 {
			delay = 9
		}
		s.slots[i][a] = delayedGrant{h: next.Owner, lease: g, openAt: step + delay}
		s.stats.started++
	}
}

func (s *delayedSetup) check(t *testing.T, limit int) {
	t.Helper()
	v := s.p.view
	live, starting := 0, 0
	for i, l := range s.life {
		mask := v.Usable[i] | v.Starting[i] | v.Draining[i]
		owners := l.Status().Owners
		if owners != RolesPerAccount*mask.Count() {
			t.Fatal("lease drift", i)
		}
		live += owners
		starting += v.Starting[i].Count()
		for a, x := range s.slots[i] {
			if (x.lease != nil) != (mask&(1<<a) != 0) || (x.ready && x.joinAt == 0) != (v.Usable[i]&(1<<a) != 0) {
				t.Fatal("owner mismatch", i, a)
			}
		}
		s.stats.grants += v.Usable[i].Count()
		switch {
		case v.Usable[i] != 0:
			s.stats.devices++
			s.wait[i] = 0
		case v.Demand[i].Target > 0 && v.Demand[i].Allowed != 0:
			s.wait[i]++
			s.stats.longest = max(s.stats.longest, s.wait[i])
			if s.wait[i] > 10 {
				s.stats.waiting++
			}
		default:
			s.wait[i] = 0
		}
	}
	if live != v.Sockets || live > s.p.budget.Sockets || starting > limit || live != RolesPerAccount*(s.stats.started-s.stats.joined) {
		t.Fatal("profile charge or setup concurrency", live, starting)
	}
	for i, c := range v.PerAccount {
		if c > s.p.budget.PerAccount[i] {
			t.Fatal("mailbox overcommit", i)
		}
	}
}

func delayedRun(t *testing.T, b ProfileBudget, build func(ProfileBudget) (*Profile, error), seed, steps, limit int) setupStats {
	p, err := build(b)
	if err != nil {
		t.Fatal(err)
	}
	s := delayedSetup{p: p}
	names := make([]string, setupAccounts)
	for a := range names {
		names[a] = strconv.Itoa(a)
	}
	var d ProfileDemand
	for i := range s.life {
		d[i] = testDemand(i%5, 8, 0x7fff)
		s.life[i], err = session.NewLifecycle(t.Context(), names)
		if err != nil {
			t.Fatal(err)
		}
	}
	updateProfile(t, p, d)
	for i := range s.life {
		s.flight[i] = attach(t, p, i)
	}
	r := rand.New(rand.NewPCG(17740, uint64(seed)))
	for step := range steps {
		i := r.IntN(setupDevices)
		switch r.IntN(5) {
		case 0:
			d[i].Target = 0
		case 1:
			d[i].Target = 1 + r.IntN(15)
		case 2:
			d[i].Allowed = Accounts(r.Uint32() & 0x7fff)
		case 3:
			d[i].Share = !d[i].Share
		}
		var retry Assignments
		if step%11 == 10 {
			for j := range s.life {
				retry[j] = p.view.Failed[j] & d[j].Allowed &^ p.view.Draining[j]
			}
		}
		if err := p.Reconcile(p.Revision(), d, retry); err != nil {
			t.Fatal(err)
		}
		checkAccounts(t, b, d, p.view.Plan)
		s.advance(t, step)
		s.start(t, step, limit)
		s.check(t, limit)
	}
	updateProfile(t, p, ProfileDemand{})
	for i := range 4 {
		s.advance(t, steps+i)
		s.check(t, limit)
	}
	if p.view.Sockets != 0 || s.stats.started != s.stats.joined || s.stats.started != s.stats.opened+s.stats.failed+s.stats.interrupted {
		t.Fatal("incomplete shutdown", s.stats)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for i, l := range s.life {
		if l.Close(ctx) != nil || p.Detach(p.Revision(), s.flight[i]) != nil {
			t.Fatal("unreleased flight or lifecycle")
		}
	}
	return s.stats
}

func TestProfileDelayedSelection(t *testing.T) {
	seeds, steps := 12, 700
	if testing.Short() {
		seeds, steps = 1, 60
	}
	for _, limit := range []int{1, 4, 8} {
		for seed := range seeds {
			b := testBudget(15, 2)
			b.Sockets = 4*(6+seed*2) + 3
			base := delayedRun(t, b, NewProfile, seed, steps, limit)
			queued := delayedRun(t, b, NewQueuedProfile, seed, steps, limit)
			for _, stats := range []setupStats{base, queued} {
				if stats.opened == 0 || (!testing.Short() && (stats.failed == 0 || stats.interrupted == 0)) {
					t.Fatalf("missing setup coverage for limit %d seed %d: %+v", limit, seed, stats)
				}
			}
			t.Logf("limit=%d seed=%d steps=%d base=%+v queued=%+v", limit, seed, steps, base, queued)
		}
	}
}
