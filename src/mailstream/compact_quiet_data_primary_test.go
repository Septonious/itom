package mailstream

import (
	"context"
	"itom.local/mailstream/v160"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRC3QuietDataPrimaryUsesIndependentReadyRole(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 6)
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	r := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	c, s := compactIOPairGrant(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false), strings.Join(ids, ","))
	for _, p := range []*compactSessionIO{c, s} {
		for _, a := range accounts[1:] {
			cr, client := p.candidate.owner.registry, p.candidate.owner.client
			compactMust(t, p.addAccount(compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), false))
		}
		for i := range p.lanes {
			compactMust(t, p.writable(ctx, i, false))
		}
	}
	c.tuning.quietDataPrimary = true
	c.tuning.dataHedge = true
	c.tuning.interactiveHedge = true
	l := &compactApplicationLink{io: c, probes: newCompactProbes(), wake: make(chan struct{}, 1)}
	c.asyncControl = newCompactAsyncControl(ctx, c, l.wake)
	defer func() {
		if c.asyncControl != nil {
			c.asyncControl.stop()
		}
	}()
	c.publishing = make(map[uint64]compactActiveAppend)
	wire, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("echo")}})
	compactMust(t, e)
	batch := []compactApplicationWork{{seq: seq, wire: wire, kind: frameData, class: compactEstablishedClass, queuedAt: time.Now(), payloadBytes: 4}}
	l.probes.replies = append(l.probes.replies, compactProbeReply{lane: 0})
	c.writerBusy[2] = compactWriterFeedback
	c.lanes[1].receiptRTT = time.Millisecond
	c.lanes[3].receiptRTT = time.Millisecond
	j, e := l.preparePublication(ctx, batch, nil)
	compactMust(t, e)
	if j.lane%2 != 1 || j.lane == 1 || j.lane == 3 {
		t.Fatal("wrong primary", j.lane)
	}
	l.capacity.cellular = true
	fallback, e := l.preparePublication(ctx, batch, nil)
	compactMust(t, e)
	if fallback.lane%2 != 0 {
		t.Fatal("cellular bypass")
	}
	l.capacity.cellular = false
	l.lastBulkActivity = time.Now()
	fallback, e = l.preparePublication(ctx, batch, nil)
	compactMust(t, e)
	if fallback.lane%2 != 0 {
		t.Fatal("bulk bypass")
	}
	l.lastBulkActivity = time.Time{}
	c.writerBusy[j.lane] = compactWriterApplication
	c.publishing[seq] = compactActiveAppend{}
	compactMust(t, l.tryInteractiveHedge(ctx, j))
	if l.hedgeInFlight != 0 {
		t.Fatal("unnecessary physical copies")
	}
	before, e := c.lanes[j.lane].writer.registry.Proof(c.lanes[j.lane].out)
	compactMust(t, e)
	l.executePublication(ctx, j)
	compactMust(t, l.completePublication(j))
	delete(c.writerBusy, j.lane)
	delete(c.writerBusy, 2)
	after, e := c.lanes[j.lane].writer.registry.Proof(c.lanes[j.lane].out)
	compactMust(t, e)
	if after.Confirmed != before.Confirmed+1 {
		t.Fatal("physical publication count")
	}
	applied := 0
	for range 4 {
		_, e = s.poll(ctx, func(fs []v160.Frame) error {
			if len(fs) != 1 || fs[0].Kind != v160.Data || string(fs[0].Payload) != "echo" {
				return v160.ErrProtocol
			}
			applied++
			return nil
		})
		compactMust(t, e)
		_, e = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
	}
	if applied != 1 || c.channel.HasPending(seq) {
		t.Fatal("logical delivery", applied)
	}
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
