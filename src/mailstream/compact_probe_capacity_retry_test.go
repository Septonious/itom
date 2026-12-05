package mailstream

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"itom.local/mailstream/v160"
)

// Model the precise result delivered by an asynchronous worker whose durable
// reservation was rejected. Retry the original request through the real TLS
// carrier and confirm a same-account authenticated reply, not mere publication.
func TestRC3UnreservedProbeCapacityRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	c, s := compactIOPair(t, ctx, accounts[0], reg, compactOwner(t, ctx, accounts[0], reg, false))
	p := newCompactProbes()
	peer := newCompactProbes()
	c.onPathControl = func(lane int, f v160.Frame) error { return p.receive(c, lane, f) }
	s.onPathControl = func(lane int, f v160.Frame) error { return peer.receive(s, lane, f) }
	c.asyncControl = newCompactAsyncControl(ctx, c, make(chan struct{}, 1))
	defer c.asyncControl.stop()
	start := time.Now()
	expiry := start.Add(3 * time.Second)
	qctx, stop := context.WithDeadline(ctx, expiry)
	defer stop()
	q := &compactProbeRequest{ctx: qctx, account: accounts[0].ID, token: 7, start: start, expires: expiry, lane: 0, done: make(chan error, 1)}
	_, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.AccountPing, Offset: q.token}})
	compactMust(t, e)
	p.waiting[q.token] = q
	p.publications[seq] = expiry
	c.claimPublicationWriter(0, compactWriterProbe, false)
	c.asyncControl.ready <- compactControlResult{lane: 0, err: v160.ErrCapacity, complete: func(e error) error { return p.completePublication(c, 0, v160.AccountPing, q.token, seq, expiry, e) }}
	_, e = c.asyncControl.collect()
	compactMust(t, e)
	if c.channel.HasPending(seq) || len(p.deferred) != 1 || p.deferred[0] != q || p.waiting[q.token] != nil || len(p.publications) != 0 || q.start != start || q.expires != expiry || c.writerBusy[0] != compactWriterIdle {
		t.Fatal("unsafe retry state")
	}
	select {
	case e := <-q.done:
		t.Fatal("completed before actual probe", e)
	default:
	}
	for {
		_, e = c.asyncControl.collect()
		compactMust(t, e)
		_, e = p.step(ctx, c)
		compactMust(t, e)
		_, e = s.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
		_, e = peer.step(ctx, s)
		compactMust(t, e)
		_, e = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
		select {
		case e := <-q.done:
			compactMust(t, e)
			if c.lanes[0].probeRTT <= 0 || q.start != start || q.expires != expiry || len(p.deferred) != 0 {
				t.Fatal("retry changed probe identity or deadline")
			}
			return
		case <-qctx.Done():
			t.Fatal("retry missed original deadline", qctx.Err())
		default:
			time.Sleep(time.Millisecond)
		}
	}
}

func TestRC3ProbeCapacityRetryHonorsBounds(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	c, _ := compactIOPair(t, ctx, accounts[0], reg, compactOwner(t, ctx, accounts[0], reg, false))
	for _, tc := range []string{"expired", "full", "charged"} {
		t.Run(tc, func(t *testing.T) {
			p := newCompactProbes()
			now := time.Now()
			expiry := now.Add(time.Second)
			if tc == "expired" {
				expiry = now.Add(-time.Millisecond)
			}
			q := &compactProbeRequest{ctx: ctx, account: accounts[0].ID, token: 7, start: now, expires: expiry, lane: 0, done: make(chan error, 1)}
			_, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.AccountPing, Offset: q.token}})
			compactMust(t, e)
			p.waiting[q.token] = q
			p.publications[seq] = expiry
			if tc == "full" {
				p.deferred = make([]*compactProbeRequest, 32)
			}
			if tc == "charged" {
				c.asyncControl = newCompactAsyncControl(ctx, c, make(chan struct{}, 1))
				defer c.asyncControl.stop()
				c.claimPublicationWriter(0, compactWriterProbe, false)
				res, e := c.lanes[0].writer.registry.Reserve(c.lanes[0].out, []int{64}, false)
				compactMust(t, e)
				called := false
				c.asyncControl.ready <- compactControlResult{lane: 0, reserved: res, err: v160.ErrCapacity, complete: func(e error) error {
					called = true
					return p.completePublication(c, 0, v160.AccountPing, q.token, seq, expiry, e)
				}}
				_, e = c.asyncControl.collect()
				if e == nil || called || !c.channel.HasPending(seq) || len(p.deferred) != 0 {
					t.Fatal("charged failure retried", e)
				}
				return
			}
			compactMust(t, p.completePublication(c, 0, v160.AccountPing, q.token, seq, expiry, v160.ErrCapacity))
			select {
			case e := <-q.done:
				if !errors.Is(e, v160.ErrCapacity) {
					t.Fatal(e)
				}
			default:
				t.Fatal("failure concealed")
			}
			if c.channel.HasPending(seq) || len(p.deferred) > 32 {
				t.Fatal("capacity leaked")
			}
		})
	}
}
