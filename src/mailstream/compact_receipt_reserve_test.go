package mailstream

import (
	"context"
	"itom.local/mailstream/v160"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRC3ReceiptReservationPrefersIndependentAccount(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 2)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	c, s := compactIOPairGrant(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false), strings.Join([]string{accounts[0].ID, accounts[1].ID}, ","))
	for _, p := range []*compactSessionIO{c, s} {
		cr, client := p.candidate.owner.registry, p.candidate.owner.client
		a := accounts[1]
		compactMust(t, p.addAccount(compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), false))
		for i := range p.lanes {
			compactMust(t, p.writable(ctx, i, false))
		}
	}
	c.tuning.reserveReceiptAccounts = true
	c.tuning.feedbackCoalesce = 0
	c.asyncControl = newCompactAsyncControl(ctx, c, make(chan struct{}, 1))
	defer func() {
		if c.asyncControl != nil {
			c.asyncControl.stop()
		}
	}()
	c.lanes[0].receiptRTT = time.Millisecond
	c.lanes[2].receiptRTT = time.Second
	p := newCompactProbes()
	p.waiting[1] = &compactProbeRequest{lane: 0}
	// Despite lower measured RTT, the active pinned account is spared.
	protected := p.reservedControl(c)
	if lane, e := c.chooseReceiptWriter(ctx, protected); e != nil || lane != 2 {
		t.Fatal(lane, e)
	}
	_, seq, e := s.channel.Send([]v160.Frame{{Kind: v160.Ping, Offset: 123}})
	compactMust(t, e)
	c.receipts[seq] = struct{}{}
	compactMust(t, c.flushAsync(ctx, protected))
	if c.writerBusy[0] != compactWriterIdle || c.writerBusy[2] == compactWriterIdle {
		t.Fatal("wrong receipt writer")
	}
	for c.writerBusy[2] != compactWriterIdle {
		_, e = c.asyncControl.collect()
		compactMust(t, e)
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	for range 4 {
		_, e = s.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
	}
	if s.channel.HasPending(seq) {
		t.Fatal("receipt was lost")
	}
	// Protection is soft when all accounts are reserved; no credit deadlock.
	p.deferred = append(p.deferred, &compactProbeRequest{account: accounts[1].ID, lane: -1})
	if lane, e := c.chooseReceiptWriter(ctx, p.reservedControl(c)); e != nil || lane != 0 {
		t.Fatal(lane, e)
	}
	// Slot acknowledgements must not inherit the soft receipt policy.
	c.acks = [][]byte{{1}}
	if lane, e := c.chooseReceiptWriter(ctx, protected); e != nil || lane != 0 {
		t.Fatal(lane, e)
	}
	c.acks = nil
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
