package session

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func setupLease(t *testing.T) (*Lifecycle, *AccountLease) {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(stop)
	s, err := NewLifecycle(ctx, []string{"one"})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := s.AcquireAccount(1, "one")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lease.Release)
	return s, lease
}

func TestStartRolesLimits(t *testing.T) {
	for n := 1; n <= 4; n++ {
		s, g := setupLease(t)
		var active, peak atomic.Int32
		var joined [4]atomic.Int32
		barrier := make(chan struct{})
		open := func(ctx context.Context, r Role) error {
			defer active.Add(-1)
			count := active.Add(1)
			for v := peak.Load(); v < count; v = peak.Load() {
				if peak.CompareAndSwap(v, count) {
					break
				}
			}
			if count == int32(n) {
				select {
				case <-barrier:
				default:
					close(barrier)
				}
			}
			select {
			case <-barrier:
			case <-ctx.Done():
				return ctx.Err()
			}
			joined[r].Add(1)
			return nil
		}
		for _, invalid := range []int{-1, 0, 5} {
			if g.StartRoles(invalid, open) != ErrOwner {
				t.Fatal("invalid width admitted")
			}
		}
		if g.StartRoles(n, nil) != ErrOwner || g.StartRoles(n, open) != nil || g.StartRoles(n, open) != ErrOwner {
			t.Fatal("invalid setup ownership", n)
		}
		if active.Load() != 0 || !s.CurrentAccount(g) || peak.Load() != int32(n) {
			t.Fatal("wrong concurrency", n, peak.Load())
		}
		for i := range joined {
			if joined[i].Load() != 1 {
				t.Fatal("missing or repeated role", i)
			}
		}
		g.Release()
		if s.Status().Owners != 0 {
			t.Fatal("owners retained")
		}
	}
}

func TestStartRolesPartialFailure(t *testing.T) {
	s, g := setupLease(t)
	sentinel := errors.New("test setup failed")
	var entered, joined atomic.Int32
	started := make(chan struct{})
	failWriter := make(chan struct{})
	finish := make(chan error, 1)
	go func() {
		finish <- g.StartRoles(2, func(ctx context.Context, r Role) error {
			defer joined.Add(1)
			entered.Add(1)
			switch r {
			case ControlReader:
				close(started)
				<-ctx.Done()
				return ctx.Err()
			case ControlWriter:
				select {
				case <-failWriter:
				case <-ctx.Done():
					return ctx.Err()
				}
				return sentinel
			default:
				return errors.New("unexpected extra role")
			}
		})
	}()
	select {
	case <-started:
	case err := <-finish:
		t.Fatal("workers failed to start", err)
	}
	// Keep setup in progress until the duplicate attempt returns. Otherwise
	// both channels above can be ready before the observer is scheduled.
	duplicate := g.StartRoles(1, func(context.Context, Role) error { return nil })
	close(failWriter)
	if duplicate != ErrOwner {
		t.Fatal("double setup")
	}
	if err := <-finish; err != sentinel || entered.Load() != 2 || joined.Load() != 2 || s.CurrentAccount(g) || s.Status().Owners != 4 {
		t.Fatal("partial setup", err)
	}
	if _, err := s.AcquireAccount(1, "one"); err != ErrOwner {
		t.Fatal("failed account released")
	}
	g.Release()
	replacement, err := s.AcquireAccount(1, "one")
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Release()
	if g.StartRoles(1, func(context.Context, Role) error { return nil }) != ErrOwner || !s.CurrentAccount(replacement) {
		t.Fatal("stale callback")
	}
}

func TestStartRolesCancellation(t *testing.T) {
	s, g := setupLease(t)
	var calls int
	open := func(context.Context, Role) error {
		calls++
		if calls == 3 {
			g.Stop()
		}
		return nil
	}
	if err := g.StartRoles(1, open); err != context.Canceled || calls != 3 || s.Status().Owners != 4 {
		t.Fatal("cancellation hidden", err, calls)
	}
	if g.StartRoles(1, open) != ErrOwner || calls != 3 {
		t.Fatal("cancelled lease reused")
	}
}
