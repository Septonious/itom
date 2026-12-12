package session

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func setup(t *testing.T) *Lifecycle {
	t.Helper()
	s, e := NewLifecycle(context.Background(), []string{"account-a", "account-b"})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		ctx, c := context.WithTimeout(context.Background(), time.Second)
		defer c()
		if e := s.Close(ctx); e != nil {
			t.Error(e)
		}
	})
	return s
}
func acquire(t *testing.T, s *Lifecycle, epoch uint64, account string, role Role) *Lease {
	t.Helper()
	l, e := s.Acquire(epoch, account, role)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(l.Release)
	return l
}
func TestExclusiveRoleOwnership(t *testing.T) {
	s := setup(t)
	l := acquire(t, s, 1, "account-a", DataReader)
	if _, e := s.Acquire(1, "account-a", DataReader); !errors.Is(e, ErrOwner) {
		t.Fatal(e)
	}
	if _, e := s.Acquire(1, "unconfigured", DataReader); !errors.Is(e, ErrOwner) {
		t.Fatal(e)
	}
	if _, e := s.Acquire(1, "account-a", Role(4)); !errors.Is(e, ErrOwner) {
		t.Fatal(e)
	}
	if !s.Current(l) {
		t.Fatal("valid owner rejected")
	}
	l.Release()
	replacement := acquire(t, s, 1, "account-a", DataReader)
	l.Release()
	if s.Current(l) || !s.Current(replacement) {
		t.Fatal("old release altered replacement")
	}
}
func TestEpochFencingAndDrain(t *testing.T) {
	s := setup(t)
	l := acquire(t, s, 1, "account-a", DataWriter)
	result := make(chan uint64, 1)
	go func() {
		e, err := s.Advance(context.Background(), 1)
		if err != nil {
			t.Error(err)
		}
		result <- e
	}()
	select {
	case <-l.Context().Done():
	case <-time.After(time.Second):
		t.Fatal("epoch not cancelled")
	}
	if s.Current(l) {
		t.Fatal("stale observation accepted")
	}
	if _, e := s.Acquire(1, "account-b", ControlReader); !errors.Is(e, ErrDraining) {
		t.Fatal(e)
	}
	select {
	case <-result:
		t.Fatal("epoch advanced before cleanup")
	default:
	}
	l.Release()
	select {
	case e := <-result:
		if e != 2 {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("epoch did not advance")
	}
	if _, e := s.Acquire(1, "account-a", DataWriter); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	newLease := acquire(t, s, 2, "account-a", DataWriter)
	if !s.Current(newLease) {
		t.Fatal("new owner not active")
	}
}
func TestDrainTimeoutRemainsFenced(t *testing.T) {
	s := setup(t)
	l := acquire(t, s, 1, "account-a", ControlWriter)
	ctx, c := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer c()
	if _, e := s.Advance(ctx, 1); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	if x := s.Status(); x.State != Draining || x.Owners != 1 || x.Epoch != 1 {
		t.Fatal(x)
	}
	l.Release()
	if x, e := s.Advance(context.Background(), 1); e != nil || x != 2 {
		t.Fatal(x, e)
	}
}
func TestCloseWinsOverEpochAdvance(t *testing.T) {
	s := setup(t)
	l := acquire(t, s, 1, "account-b", DataReader)
	res := make(chan error, 1)
	go func() { _, e := s.Advance(context.Background(), 1); res <- e }()
	<-l.Context().Done()
	ctx, c := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer c()
	if e := s.Close(ctx); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	if _, e := s.Acquire(1, "account-b", ControlReader); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
	l.Release()
	if e := <-res; !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
	if e := s.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
	if s.Status().State != Closed {
		t.Fatal(s.Status())
	}
	if _, e := s.Advance(context.Background(), 1); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
}
func TestConcurrentAdvanceCannotDoubleIncrement(t *testing.T) {
	s := setup(t)
	var wg sync.WaitGroup
	res := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.Advance(context.Background(), 1); res <- e }()
	}
	wg.Wait()
	close(res)
	success := 0
	for e := range res {
		if e == nil {
			success++
		} else if !errors.Is(e, ErrStale) {
			t.Error(e)
		}
	}
	if success != 1 || s.Status().Epoch != 2 {
		t.Fatal(success, s.Status())
	}
}
func TestParentCancellationFencesAdmission(t *testing.T) {
	ctx, c := context.WithCancel(context.Background())
	s, e := NewLifecycle(ctx, []string{"a"})
	if e != nil {
		t.Fatal(e)
	}
	l := acquire(t, s, 1, "a", ControlReader)
	c()
	<-l.Context().Done()
	if s.Current(l) {
		t.Fatal("parent-cancelled owner current")
	}
	if _, e = s.Acquire(1, "a", DataReader); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
	l.Release()
	if e = s.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
}
