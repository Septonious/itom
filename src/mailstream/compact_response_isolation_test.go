package mailstream

import (
	"context"
	"itom.local/mailstream/v160"
	"path/filepath"
	"testing"
	"time"
)

func TestRC3RawResponseReceiptCredit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPair(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false))
	c.tuning.responseIsolation = true
	l := &compactApplicationLink{io: c}
	l.updateQuietPolicy(false, false, time.Now())
	c.asyncControl = newCompactAsyncControl(ctx, c, make(chan struct{}, 1))
	defer c.asyncControl.stop()
	_, receipt, e := s.channel.Send([]v160.Frame{{Kind: v160.Ping, Offset: 55}})
	compactMust(t, e)
	c.receipts[receipt] = struct{}{}
	wire, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.AccountPong, Offset: 44}})
	compactMust(t, e)
	before, e := c.lanes[0].writer.registry.Proof(c.lanes[0].out)
	compactMust(t, e)
	compactMust(t, c.asyncControl.submit(ctx, 0, wire, false, nil, &compactProbePublication{token: 44, record: seq, kind: "account_pong"}))
	if len(c.receipts) != 0 {
		t.Fatal("receipt not transferred")
	}
	for c.writerBusy[0] != compactWriterIdle {
		_, e = c.asyncControl.collect()
		compactMust(t, e)
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	after, e := c.lanes[0].writer.registry.Proof(c.lanes[0].out)
	compactMust(t, e)
	if after.Confirmed != before.Confirmed+1 {
		t.Fatal("extra publication")
	}
	applied := 0
	s.onPathControl = func(lane int, f v160.Frame) error {
		if lane != 0 || f.Kind != v160.AccountPong || f.Offset != 44 {
			return v160.ErrProtocol
		}
		applied++
		return nil
	}
	for range 4 {
		_, e = s.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
		_, e = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
	}
	if applied != 1 || s.channel.HasPending(receipt) || c.channel.HasPending(seq) {
		t.Fatal("logical credit leak", applied)
	}
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
