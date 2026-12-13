package session

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestAccountLeaseConflict(t *testing.T) {
	s, err := NewLifecycle(t.Context(), []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcquireAccount(1, "other"); err != ErrOwner {
		t.Fatal("unknown account")
	}
	if _, err := s.AcquireAccount(2, "one"); err != ErrStale {
		t.Fatal("future epoch")
	}
	for role := ControlReader; role <= DataWriter; role++ {
		before, err := s.Acquire(1, "one", role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.AcquireAccount(1, "one"); err != ErrOwner || !s.Current(before) || s.Status().Owners != 1 {
			t.Fatal("partial acquisition", role)
		}
		before.Release()
	}
	a, err := s.AcquireAccount(1, "one")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.AcquireAccount(1, "two")
	if err != nil || !s.CurrentAccount(a) || !s.CurrentAccount(b) || s.Status().Owners != 8 {
		t.Fatal(err)
	}
	a.Stop()
	if s.CurrentAccount(a) || !s.CurrentAccount(b) || s.Status().Owners != 8 {
		t.Fatal("cancellation released a slot")
	}
	for role := ControlReader; role <= DataWriter; role++ {
		if _, err := s.Acquire(1, "one", role); err != ErrOwner {
			t.Fatal("stolen role", role)
		}
	}
	a.Release()
	r, err := s.AcquireAccount(1, "one")
	if err != nil {
		t.Fatal(err)
	}
	a.Release()
	if !s.CurrentAccount(r) || s.Status().Owners != 8 {
		t.Fatal("late release")
	}
	r.Release()
	b.Release()
	if s.Status().Owners != 0 {
		t.Fatal("leak")
	}
}

func TestAccountLeaseJoin(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	s, err := NewLifecycle(parent, []string{"one"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.AcquireAccount(1, "one")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	result := make(chan error, 1)
	go func() { _, err := s.Advance(ctx, 1); result <- err }()
	select {
	case <-a.Context().Done():
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if s.CurrentAccount(a) || s.Status().Owners != 4 || s.Status().State != Draining {
		t.Fatal("epoch advanced before join")
	}
	a.Release()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	b, err := s.AcquireAccount(2, "one")
	if err != nil || b.Epoch() != 2 || s.CurrentAccount(a) {
		t.Fatal(err)
	}
	cancel()
	if s.CurrentAccount(b) || s.Status().Owners != 4 {
		t.Fatal("cancelled owner")
	}
	if _, err := s.AcquireAccount(2, "one"); err != ErrClosed {
		t.Fatal(err)
	}
	b.Release()
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestAccountLeaseConcurrent(t *testing.T) {
	s, err := NewLifecycle(t.Context(), []string{"one"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for range 100 {
				if i%2 == 0 {
					a, err := s.AcquireAccount(1, "one")
					if err == ErrOwner {
						continue
					}
					if err != nil || !s.CurrentAccount(a) || s.Status().Owners != 4 {
						t.Error("incomplete group", err)
						return
					}
					a.Stop()
					a.Release()
				} else {
					a, err := s.Acquire(1, "one", Role(i/2))
					if err == ErrOwner {
						continue
					}
					if err != nil || !s.Current(a) {
						t.Error("lost lease", err)
						return
					}
					a.Release()
				}
			}
		})
	}
	wg.Wait()
	if s.Status().Owners != 0 {
		t.Fatal("leak")
	}
}
