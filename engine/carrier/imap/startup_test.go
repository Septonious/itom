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
			startupTrial(t, workers, false, 0)
		})
	}
	t.Run("stalled", func(t *testing.T) { startupTrial(t, 2, true, 0) })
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
			startupTrial(t, workers, false, 40*time.Millisecond)
		})
	}
}

func startupTrial(t *testing.T, workers int, stall bool, delay time.Duration) {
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
				if err := g.openFixture(configs[path]); err != nil {
					done <- event{path, err}
					return
				}
				close(opened)
				<-g.lease.Context().Done()
				done <- event{path, g.lease.Context().Err()}
				return
			}
			done <- event{path, g.openFixture(configs[path])}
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
	if first < 4*delay || full < 4*delay*time.Duration(accounts/workers) || first > full || warmFirst > warmFull {
		t.Fatal("impossible setup timing", first, full, warmFirst, warmFull)
	}
	t.Logf("START workers=%d login_ms=%d stall=%t first=%v full=%v warm=%v warmFull=%v", workers, delay/time.Millisecond, stall, first, full, warmFirst, warmFull)
}
