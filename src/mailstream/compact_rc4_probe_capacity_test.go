package mailstream

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"itom.local/mailstream/v160"
)

func TestRC4SharedControlLeavesOrdinaryHeadroom(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPair(t, ctx, accounts[0], reg, compactOwner(t, ctx, accounts[0], reg, false))
	c.tuning.controlPipeline = true
	c.quietFastPath = true
	c.writerBusy = make(map[int]compactWriterWork)
	lane := &c.lanes[0]
	r := lane.writer.registry
	proof, err := r.Proof(lane.out)
	compactMust(t, err)
	sizes := make([]int, lane.out.Folder.Type.OrdinaryLimit()-1-proof.Messages)
	for i := range sizes {
		sizes[i] = 128
	}
	// These are explicitly unsent reservations: no fabricated provider UIDs.
	reservations, err := r.Reserve(lane.out, sizes, false)
	compactMust(t, err)
	c.claimPublicationWriter(0, compactWriterApplication, true)
	if !c.canShareControl(0) {
		t.Fatal("fixture did not admit shared writer depth")
	}
	if err := c.writable(ctx, 0, false, true); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("second tag admitted at the last ordinary slot", err)
	}
	c.releasePublicationWriter(0, true)
	for _, q := range reservations {
		compactMust(t, r.CancelUnsent(q))
	}
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}

func TestRC4ProbeRetriesUnsentReservationCapacity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPair(t, ctx, accounts[0], reg, compactOwner(t, ctx, accounts[0], reg, false))
	c.tuning.controlPipeline = false
	c.asyncControl = newCompactAsyncControl(ctx, c, make(chan struct{}, 1))
	defer func() {
		if c.asyncControl != nil {
			c.asyncControl.stop()
		}
	}()
	p := newCompactProbes()
	lane := &c.lanes[0]
	w := lane.writer
	r := w.registry
	before, err := r.Usage(lane.out)
	compactMust(t, err)
	q := &compactProbeRequest{ctx: ctx, account: accounts[0].ID, token: 7, start: time.Now(), done: make(chan error, 1), lane: -1}
	p.requests <- q
	// Hold the worker at the mailbox lock until an independent ledger
	// reservation consumes the remaining capacity, after owner admission.
	w.mu.Lock()
	progress, e := p.step(ctx, c)
	if e != nil || !progress || p.waiting[q.token] != q || len(p.publications) != 1 {
		w.mu.Unlock()
		t.Fatal("probe not admitted", progress, e)
	}
	var oldSeq uint64
	for seq := range p.publications {
		oldSeq = seq
	}
	sizes := make([]int, lane.out.Folder.Type.OrdinaryLimit()-before.Messages)
	for i := range sizes {
		sizes[i] = 128
	}
	reservations, e := r.Reserve(lane.out, sizes, false)
	w.mu.Unlock()
	compactMust(t, e)
	for c.writerBusy[0] != compactWriterIdle {
		_, e = c.asyncControl.collect()
		compactMust(t, e)
		select {
		case <-ctx.Done():
			t.Fatal("worker never returned capacity")
		case <-time.After(time.Millisecond):
		}
	}
	select {
	case e := <-q.done:
		t.Fatal("unsent capacity ended probe", e)
	default:
	}
	if p.waiting[q.token] != nil || len(p.deferred) != 1 || p.deferred[0] != q || c.channel.HasPending(oldSeq) || len(p.publications) != 0 {
		t.Fatal("old record not abandoned or original probe lost")
	}
	failed := w.trace.snapshot()
	if failed["reserve"].Failures == 0 {
		t.Fatal("fixture did not reach durable reservation rejection")
	}
	for _, res := range reservations {
		compactMust(t, r.CancelUnsent(res))
	}
	// Retry exactly the same probe token with a fresh authenticated record.
	progress, e = p.step(ctx, c)
	compactMust(t, e)
	if !progress || p.waiting[q.token] != q || len(p.deferred) != 0 || len(p.publications) != 1 {
		t.Fatal("probe not retried")
	}
	for seq := range p.publications {
		if seq == oldSeq {
			t.Fatal("abandoned record reused")
		}
	}
	for c.writerBusy[0] != compactWriterIdle {
		_, e = c.asyncControl.collect()
		compactMust(t, e)
		select {
		case <-ctx.Done():
			t.Fatal("retry never completed")
		case <-time.After(time.Millisecond):
		}
	}
	after, e := r.Usage(lane.out)
	compactMust(t, e)
	if after.Confirmed != before.Confirmed+1 || after.Messages != before.Messages+1 || after.Reserved != 0 || after.Uncertain != 0 {
		t.Fatal("retry violated physical accounting", before, after)
	}
	count := 0
	s.onPathControl = func(lane int, f v160.Frame) error {
		if lane != 0 || f.Kind != v160.AccountPing || f.Offset != q.token {
			return v160.ErrProtocol
		}
		count++
		wire, _, err := s.channel.Send([]v160.Frame{{Kind: v160.AccountPong, Offset: f.Offset}})
		if err != nil {
			return err
		}
		return s.publish(ctx, lane, wire, false)
	}
	c.onPathControl = func(lane int, f v160.Frame) error { return p.receive(c, lane, f) }
	for range 4 {
		_, e = s.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
		_, e = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
	}
	select {
	case e := <-q.done:
		compactMust(t, e)
	default:
		t.Fatal("no authenticated pinned echo")
	}
	if count != 1 {
		t.Fatal("duplicate physical probe", count)
	}
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
