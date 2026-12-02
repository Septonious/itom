package mobile

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type rebindFake struct {
	transportPool
	closes atomic.Int32
}

func (p *rebindFake) Close() error                     { p.closes.Add(1); return nil }
func (p *rebindFake) RecordNetworkEvent(string, int64) {}

func waitUntilRebind(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("rebind condition did not become true")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRebindCoalescesAndReplacesTransport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old, fresh := &rebindFake{}, &rebindFake{}
	var starts atomic.Int32
	c := &Client{ctx: ctx, cancel: cancel, pool: old}
	c.startTransport = func(context.Context, []string) (transportPool, error) {
		if old.closes.Load() != 1 {
			t.Error("old generation not closed before reopening")
		}
		starts.Add(1)
		return fresh, nil
	}
	c.startNetworkRebind()
	defer c.Close()
	for i := 0; i < 20; i++ {
		c.RebindNetwork()
	}
	waitUntilRebind(t, func() bool { return c.currentPool() == fresh && !c.rebinding.Load() })
	if starts.Load() != 1 || old.closes.Load() != 1 {
		t.Fatal("duplicate generation")
	}
	c.Close()
	if fresh.closes.Load() != 1 {
		t.Fatal("replacement not closed exactly once")
	}
}

func TestRebindRetriesWithoutOldTransport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old, fresh := &rebindFake{}, &rebindFake{}
	var starts atomic.Int32
	c := &Client{ctx: ctx, cancel: cancel, pool: old}
	c.startTransport = func(context.Context, []string) (transportPool, error) {
		if c.currentPool() != nil {
			t.Error("transport visible during login")
		}
		if starts.Add(1) == 1 {
			return nil, errors.New("transient")
		}
		return fresh, nil
	}
	c.startNetworkRebind()
	defer c.Close()
	c.RebindNetwork()
	waitUntilRebind(t, func() bool { return c.currentPool() == fresh && !c.rebinding.Load() })
	if starts.Load() != 2 || c.rebindFailure.Load() != nil {
		t.Fatal("retry did not recover")
	}
}

func TestCloseCancelsInFlightRebind(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old, fresh := &rebindFake{}, &rebindFake{}
	started := make(chan struct{})
	c := &Client{ctx: ctx, cancel: cancel, pool: old}
	c.startTransport = func(ctx context.Context, _ []string) (transportPool, error) {
		close(started)
		<-ctx.Done()
		return fresh, nil // simulate a late successful dial after cancellation
	}
	c.startNetworkRebind()
	c.RebindNetwork()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("login not attempted")
	}
	c.Close()
	if c.currentPool() != nil || old.closes.Load() != 1 || fresh.closes.Load() != 1 {
		t.Fatal("pool leak after close")
	}
	c.RebindNetwork()
	if c.rebinding.Load() {
		t.Fatal("closed client started rebind")
	}
}

// A new bearer must cancel a stalled login, even if the old dial returns a
// late success. It must not publish that stale generation or consume a retry.
func TestRebindSupersedesStalledLogin(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old, stale, fresh := &rebindFake{}, &rebindFake{}, &rebindFake{}
	started := make(chan struct{})
	var starts atomic.Int32
	c := &Client{ctx: ctx, cancel: cancel, pool: old}
	c.startTransport = func(ctx context.Context, _ []string) (transportPool, error) {
		if starts.Add(1) == 1 {
			close(started)
			<-ctx.Done()
			return stale, nil
		}
		return fresh, nil
	}
	c.startNetworkRebind()
	defer c.Close()
	c.RebindNetwork()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("login not attempted")
	}
	c.RebindNetwork()
	waitUntilRebind(t, func() bool { return c.currentPool() == fresh && !c.rebinding.Load() })
	if starts.Load() != 2 || stale.closes.Load() != 1 || old.closes.Load() != 1 {
		t.Fatal("stale bearer was not retired exactly once")
	}
}

func TestRebindRecoversAfterThreeFailedAttempts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old, fresh := &rebindFake{}, &rebindFake{}
	var starts atomic.Int32
	c := &Client{ctx: ctx, cancel: cancel, pool: old}
	c.startTransport = func(context.Context, []string) (transportPool, error) {
		if starts.Add(1) <= 3 {
			return nil, errors.New("bearer unavailable")
		}
		return fresh, nil
	}
	c.startNetworkRebind()
	defer c.Close()
	c.RebindNetwork()
	deadline := time.After(10 * time.Second)
	for c.currentPool() != fresh || c.rebinding.Load() {
		if c.rebindFailure.Load() != nil {
			t.Fatal("temporary outage became terminal")
		}
		select {
		case <-deadline:
			t.Fatal("failed to recover after outage")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if starts.Load() != 4 || old.closes.Load() != 1 {
		t.Fatal("unexpected attempt or close count")
	}
}

func TestRebindBackoffBounded(t *testing.T) {
	if rebindBackoff(0) != 0 || rebindBackoff(1) != time.Second || rebindBackoff(500) != 5*time.Second {
		t.Fatal("invalid rebind backoff")
	}
}

type migratingPool struct {
	rebindFake
	move func(context.Context) error
}

func (p *migratingPool) RebindPaths(ctx context.Context) error { return p.move(ctx) }

func TestRebindPreservesInstalledSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := &rebindFake{}
	fresh := &migratingPool{}
	c := &Client{ctx: ctx, cancel: cancel, pool: first}
	var generation context.Context
	var moves atomic.Int32
	fresh.move = func(ctx context.Context) error {
		if generation.Err() != nil || fresh.closes.Load() != 0 {
			t.Error("live generation cancelled during migration")
		}
		moves.Add(1)
		return ctx.Err()
	}
	c.startTransport = func(life context.Context, _ []string) (transportPool, error) { generation = life; return fresh, nil }
	c.startNetworkRebind()
	defer c.Close()
	c.RebindNetwork()
	waitUntilRebind(t, func() bool { return c.currentPool() == fresh && !c.rebinding.Load() })
	c.RebindNetwork()
	waitUntilRebind(t, func() bool { return moves.Load() == 1 && !c.rebinding.Load() })
	if c.currentPool() != fresh || first.closes.Load() != 1 {
		t.Fatal("incorrect session after migration")
	}
}

type allocatedRebindPool struct {
	rebindFake
}

func (p *allocatedRebindPool) AllocatedAccountIDs() []string { return []string{"a01"} }

func TestRebindRetainsPreviousAccountsAcrossSupersededDial(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old, fresh := &allocatedRebindPool{}, &rebindFake{}
	c := &Client{ctx: ctx, cancel: cancel, pool: old}
	dialStarted := make(chan struct{})
	var attempts atomic.Int32
	c.startTransport = func(life context.Context, previous []string) (transportPool, error) {
		if len(previous) != 1 || previous[0] != "a01" {
			t.Errorf("replacement lost old reservation information: %v", previous)
		}
		if attempts.Add(1) == 1 {
			close(dialStarted)
			<-life.Done()
			return nil, life.Err()
		}
		return fresh, nil
	}
	c.startNetworkRebind()
	defer c.Close()
	c.RebindNetwork()
	select {
	case <-dialStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("first replacement did not start")
	}
	c.RebindNetwork()
	waitUntilRebind(t, func() bool { return c.currentPool() == fresh && !c.rebinding.Load() })
}
