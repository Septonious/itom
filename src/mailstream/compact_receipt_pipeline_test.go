package mailstream

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

func TestRC3ReceiptPipelineProtectsPinnedProbe(t *testing.T) {
	testRC3ReceiptPipelineProtectsPinnedProbe(t, false)
}
func TestRC3LoadedReceiptPipelineProtectsPinnedProbe(t *testing.T) {
	testRC3ReceiptPipelineProtectsPinnedProbe(t, true)
}
func testRC3ReceiptPipelineProtectsPinnedProbe(t *testing.T, loaded bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var armed atomic.Bool
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	accounts, _ := applicationMailServerAccountsCaps(t, true, false, nil, nil, 1, imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}, imap.CapUIDPlus: {}, imap.CapLiteralMinus: {}}, func(s imapserver.Session, c *imapserver.Conn) imapserver.Session {
		return pipelineTagGate{s, &armed, entered, release, false, c}
	})
	r := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	c, s := compactIOPair(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false))
	c.tuning.controlPipeline, c.tuning.receiptPipeline = true, true
	c.tuning.feedbackCoalesce = 0
	if loaded {
		c.tuning.quietOnlyCombined, c.tuning.loadedControlPipeline = true, true
		c.desktopControlPath, c.quietFastPath = true, false
	}
	l := &compactApplicationLink{io: c, probes: newCompactProbes(), wake: make(chan struct{}, 1)}
	c.asyncControl = newCompactAsyncControl(ctx, c, l.wake)
	defer func() {
		unblock()
		if c.asyncControl != nil {
			c.asyncControl.stop()
		}
	}()
	_, seq, e := s.channel.Send([]v160.Frame{{Kind: v160.Ping, Offset: 123}})
	compactMust(t, e)
	c.receipts[seq] = struct{}{}
	before, e := c.lanes[0].writer.registry.Usage(c.lanes[0].out)
	compactMust(t, e)
	armed.Store(true)
	compactMust(t, c.flushAsync(ctx))
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("first receipt tag not held")
	}
	if c.writerBusy[0] != compactWriterReceipt || !c.canShareControl(0) {
		t.Fatal("receipt did not own a shareable slot")
	}
	// The pinned probe uses exactly its requested lane; it is not diverted
	// to a faster account or treated as complete on publication.
	var wait string
	compactMust(t, l.probes.publish(ctx, c, 0, v160.AccountPing, 7, time.Now().Add(5*time.Second), &wait))
	if c.canShareControl(0) || c.pipelineDepth[0] != 2 {
		t.Fatal("third tag admitted")
	}
	for {
		u, e := c.lanes[0].writer.registry.Usage(c.lanes[0].out)
		compactMust(t, e)
		if u.Reserved == 2 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("second reservation missing", u)
		case <-time.After(time.Millisecond):
		}
	}
	unblock()
	for c.writerBusy[0] != compactWriterIdle {
		_, e = c.asyncControl.collect()
		compactMust(t, e)
		select {
		case <-ctx.Done():
			t.Fatal("tags did not drain")
		case <-time.After(time.Millisecond):
		}
	}
	after, e := c.lanes[0].writer.registry.Usage(c.lanes[0].out)
	compactMust(t, e)
	if after.Confirmed != before.Confirmed+2 || after.Reserved != 0 || after.Uncertain != 0 {
		t.Fatal("physical credit", before, after)
	}
	probes := 0
	s.onPathControl = func(lane int, f v160.Frame) error {
		if lane != 0 || f.Kind != v160.AccountPing || f.Offset != 7 {
			return v160.ErrProtocol
		}
		probes++
		return nil
	}
	for range 4 {
		_, e = s.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
	}
	if s.channel.HasPending(seq) || probes != 1 {
		t.Fatal("receipt or pinned probe not applied exactly once", probes)
	}
	c.claimPublicationWriter(0, compactWriterFeedback, true)
	if c.canShareControl(0) || !errors.Is(c.writable(ctx, 0, false, true), v160.ErrCapacity) {
		t.Fatal("urgent feedback shareable")
	}
	c.releasePublicationWriter(0, true)
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}

func TestRC3LoadedControlPipelinePolicy(t *testing.T) {
	s := &compactSessionIO{tuning: compactTuning{controlPipeline: true, receiptPipeline: true, quietOnlyCombined: true, loadedControlPipeline: true}, lanes: make([]compactIOLane, 2), writerBusy: make(map[int]compactWriterWork)}
	s.claimPublicationWriter(0, compactWriterReceipt, true)
	if s.canShareControl(0) {
		t.Fatal("cellular admitted")
	}
	s.desktopControlPath = true
	if !s.canShareControl(0) || s.fastPolicy(true) {
		t.Fatal("bulk control policy not isolated")
	}
	s.claimPublicationWriter(0, compactWriterProbe, true)
	if s.canShareControl(0) {
		t.Fatal("third tag admitted")
	}
	s.releasePublicationWriter(0, true)
	s.releasePublicationWriter(0, true)
	s.claimPublicationWriter(0, compactWriterFeedback, true)
	if s.canShareControl(0) {
		t.Fatal("urgent feedback shareable")
	}
}
