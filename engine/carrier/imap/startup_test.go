package imap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/conductor"
	"itom.local/engine/session"
)

// Compare startup orders using only the loopback stores and fixture accounts.
// Worker completion and independent delivery are separate. All account
// state transitions, publication checks and admissions run on one scheduler.
func TestProfileStartup(t *testing.T) {
	if testing.Short() {
		t.Skip("eight loopback TLS stores")
	}
	for _, workers := range []int{1, 2, 4, 8} {
		t.Run(fmt.Sprintf("workers%d", workers), func(t *testing.T) {
			startupTrial(t, workers, 1, false, 0)
		})
	}
	t.Run("stalled", func(t *testing.T) { startupTrial(t, 2, 1, true, 0) })
}

// Attribute a known delay to each of the four role logins. The loopback
// fixture has no injected DNS, TLS, APPEND, FETCH or publication delay.
type delayedStartup struct {
	imapserver.Session
	delay time.Duration
}

func (s delayedStartup) Login(user, password string) error {
	time.Sleep(s.delay)
	return s.Session.Login(user, password)
}

func TestProfileStartupDelayed(t *testing.T) {
	if testing.Short() {
		t.Skip("timed loopback study")
	}
	for _, workers := range []int{1, 2, 4, 8} {
		t.Run(fmt.Sprintf("workers%d", workers), func(t *testing.T) {
			startupTrial(t, workers, 1, false, 40*time.Millisecond)
		})
	}
}

// Keep at most four concurrent role logins and 32 charged sockets. Vary
// the division between accounts and roles within an account.
func TestProfileStartupEqualBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("timed loopback study")
	}
	for _, delay := range []time.Duration{0, 40 * time.Millisecond} {
		for _, workers := range []int{1, 2, 4} {
			roles := 4 / workers
			t.Run(fmt.Sprintf("login%dms/accounts%d/roles%d", delay.Milliseconds(), workers, roles), func(t *testing.T) {
				startupTrial(t, workers, roles, false, delay)
			})
		}
	}
	t.Run("stalled", func(t *testing.T) { startupTrial(t, 2, 2, true, 0) })
}

func startupTrial(t *testing.T, workers, roles int, stall bool, delay time.Duration) {
	const accounts = 8
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	var configs [accounts]TLSConfig
	var count [accounts]*atomic.Int32
	var grants [accounts]*grantFixture
	b := conductor.ProfileBudget{Count: 15, Sockets: accounts * conductor.RolesPerAccount}
	var names []string
	for i := range configs {
		var wrap func(imapserver.Session) imapserver.Session
		if delay != 0 {
			wrap = func(s imapserver.Session) imapserver.Session { return delayedStartup{s, delay} }
		}
		configs[i], count[i] = tlsFixtureWith(t, wrap)
		configs[i].Timeout = 4 * time.Second
		b.PerAccount[i] = conductor.RolesPerAccount
		names = append(names, fmt.Sprint(i))
	}
	// The local servers and their test certificates are outside the clock.
	clock := time.Now()
	p, err := conductor.NewProfile(b)
	if err != nil {
		t.Fatal(err)
	}
	d := conductor.ProfileDemand{{Generation: 1, Target: accounts, Allowed: 1<<accounts - 1}}
	if err = p.Reconcile(p.Revision(), d, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	s, err := session.NewLifecycle(ctx, names)
	if err != nil {
		t.Fatal(err)
	}
	f, err := p.Attach(p.Revision(), 0, 0, conductor.Config{Accounts: b.Count, Unit: 1024, Ceiling: 64 << 10, Target: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	type event struct {
		path int
		err  error
	}
	done := make(chan event, accounts)
	opened := make(chan struct{})
	outstanding, peak := 0, 0
	start := func(path int, hold bool) {
		v, err := p.ReserveNext(p.Revision(), workers)
		if err != nil || v.Device != 0 || v.Account != path {
			t.Fatal("wrong reservation", v.Device, v.Account, err)
		}
		g := leaseGrant(t, v.Owner, f, s, path)
		grants[path] = g
		outstanding++
		peak = max(peak, outstanding)
		wg.Go(func() {
			if hold {
				// Four live connections, no verified publication. The
				// account cannot admit work and still owns its sockets.
				if err := g.openFixture(configs[path], roles); err != nil {
					done <- event{path, err}
					return
				}
				close(opened)
				<-g.lease.Context().Done()
				done <- event{path, g.lease.Context().Err()}
				return
			}
			done <- event{path, g.openFixture(configs[path], roles)}
		})
	}
	next := 0
	for next < workers {
		start(next, stall && next == 0)
		next++
	}
	if p.Snapshot().Usable[0] != 0 || s.Status().Owners != workers*conductor.RolesPerAccount {
		t.Fatal("premature readiness or incorrect lease count")
	}
	var first time.Duration
	firstPath := -1
	retried := false
	for verified := 0; verified < accounts; {
		var e event
		select {
		case e = <-done:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		outstanding--
		g := grants[e.path]
		if e.err != nil {
			if !stall || e.path != 0 || retried || !errors.Is(e.err, context.Canceled) || !p.Retiring(g.owner) {
				t.Fatal("start", e.path, e.err)
			}
			g.close()
			if p.Joined(g.owner) != nil || p.Reconcile(p.Revision(), d, conductor.Assignments{1}) != nil {
				t.Fatal("failed recovery")
			}
			retried = true
			start(0, false)
			continue
		}
		g.verifyGrant(t, p, s, 0, clock)
		if next < accounts {
			start(next, false)
			next++
		}
		g.transfer(t, clock, 200+e.path, nil)
		verified++
		if verified == 1 {
			first, firstPath = time.Since(clock), e.path
			if stall {
				// Establish a known four-socket stall before failing
				// this one owner. This barrier is outside the first-byte clock.
				select {
				case <-opened:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				left := grants[0]
				if e.path == 0 || p.Snapshot().Starting[0]&1 == 0 || p.Failed(left.owner) != nil {
					t.Fatal("first owner was not isolated")
				}
				left.lease.Stop()
			}
		}
		v := p.Snapshot()
		if v.Usable[0].Count() != verified || s.Status().Owners != v.Sockets || v.Sockets > b.Sockets || outstanding > workers {
			t.Fatal("owner counters", verified, v.Sockets, outstanding)
		}
	}
	full := time.Since(clock)
	if retried != stall || outstanding != 0 || peak != workers || p.Snapshot().Sockets != b.Sockets {
		t.Fatal("incomplete startup")
	}
	warm := time.Now()
	grants[firstPath].transfer(t, clock, 300+firstPath, nil)
	warmFirst := time.Since(warm)
	for i, g := range grants {
		if i != firstPath {
			g.transfer(t, clock, 300+i, nil)
		}
	}
	warmFull := time.Since(warm)
	if err := p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	for i, g := range grants {
		want := int32(conductor.RolesPerAccount)
		if stall && i == 0 {
			want *= 2
		}
		if count[i].Load() != want {
			t.Fatalf("account %d opened %d sockets, want %d", i, count[i].Load(), want)
		}
		g.close()
		if err := p.Joined(g.owner); err != nil {
			t.Fatal(err)
		}
	}
	if p.Snapshot().Sockets != 0 || p.Detach(p.Revision(), f) != nil || s.Status().Owners != 0 || s.Close(ctx) != nil {
		t.Fatal("unsettled account")
	}
	roleDelay := time.Duration(conductor.RolesPerAccount/roles) * delay
	if first < roleDelay || full < roleDelay*time.Duration(accounts/workers) || first > full || warmFirst > warmFull {
		t.Fatal("impossible setup timing", first, full, warmFirst, warmFull)
	}
	t.Logf("START workers=%d roles=%d login_ms=%d stall=%t first=%v full=%v warm=%v warmFull=%v", workers, roles, delay/time.Millisecond, stall, first, full, warmFirst, warmFull)
}

// Two live control sockets, a blocked reader and a failed data writer.
// The completed sockets must still be closed by the owner before join.
func TestProfileStartupPartial(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cfg, count := tlsFixture(t)
	budget := conductor.ProfileBudget{Count: 1, Sockets: 4}
	budget.PerAccount[0] = 4
	p, err := conductor.NewProfile(budget)
	if err != nil {
		t.Fatal(err)
	}
	d := conductor.ProfileDemand{{Generation: 1, Target: 1, Allowed: 1}}
	if err = p.Reconcile(p.Revision(), d, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	s, err := session.NewLifecycle(ctx, []string{"0"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := p.ReserveNext(p.Revision(), 1)
	if err != nil {
		t.Fatal(err)
	}
	g := leaseGrant(t, first.Owner, nil, s, 0)
	live := make(chan struct{}, 2)
	reader := make(chan struct{})
	stop := errors.New("injected writer setup failure")
	err = g.lease.StartRoles(4, func(ctx context.Context, r session.Role) error {
		switch r {
		case session.DataWriter:
			for range 2 {
				select {
				case <-live:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			select {
			case <-reader:
				return stop
			case <-ctx.Done():
				return ctx.Err()
			}
		case session.DataReader:
			close(reader)
			<-ctx.Done()
			return ctx.Err()
		default:
			m, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
			if err != nil {
				return err
			}
			g.conn[r] = m
			live <- struct{}{}
			return nil
		}
	})
	if err != stop || count.Load() != 2 || s.CurrentAccount(g.lease) || p.Failed(g.owner) != nil {
		t.Fatal("partial failure", err)
	}
	v := p.Snapshot()
	if v.Usable[0] != 0 || v.Draining[0] != 1 || v.Sockets != 4 || s.Status().Owners != 4 || p.Verified(g.owner) != conductor.ErrRevision {
		t.Fatal("partial setup released or published")
	}
	a, b := g.conn[session.ControlReader], g.conn[session.ControlWriter]
	g.close()
	for _, m := range []*Mailbox{a, b} {
		if _, err := m.Inspect(ctx, "fixture-retention"); !errors.Is(err, ErrClosed) {
			t.Fatal("control socket not closed", err)
		}
	}
	if p.Joined(g.owner) != nil || p.Snapshot().Sockets != 0 || s.Status().Owners != 0 || s.Close(ctx) != nil {
		t.Fatal("stale charge")
	}
}
