package session

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLifecycleParentCancellationStatus(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := NewLifecycle(parent, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	l := acquire(t, s, 1, "a", ControlReader)
	cancel()
	if got := s.Status(); got != (Status{Epoch: 1, State: Closing, Owners: 1}) {
		t.Fatalf("cancelled parent not fenced: %+v", got)
	}
	l.Release()
	if got := s.Status(); got != (Status{Epoch: 1, State: Closing}) {
		t.Fatalf("release incorrectly acknowledges Close: %+v", got)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.Status(); got != (Status{Epoch: 1, State: Closed}) {
		t.Fatal(got)
	}
}

func TestLifecycleParentCancellationUnblocksAdvance(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := NewLifecycle(parent, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	l := acquire(t, s, 1, "a", ControlReader)
	result := make(chan error, 1)
	go func() {
		_, err := s.Advance(context.Background(), 1)
		result <- err
	}()
	select {
	case <-l.Context().Done():
	case <-time.After(time.Second):
		t.Fatal("advance did not start draining")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("advance blocked on an unjoined owner after parent cancellation")
	}
	if got := s.Status(); got != (Status{Epoch: 1, State: Closing, Owners: 1}) {
		t.Fatal(got)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := s.Close(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("unjoined owner incorrectly closed: %v", err)
	}
	l.Release()
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
