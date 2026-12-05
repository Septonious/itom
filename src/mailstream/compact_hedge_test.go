package mailstream

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"itom.local/mailstream/v160"
)

// Exercise the real async writer, physical storage accounting and replay
// owner with two copies of one authenticated interactive record.
func TestRC3InteractiveHedgeExactlyOnce(t *testing.T) { testRC3HedgeExactlyOnce(t, false, false) }
func TestRC3CrossRoleHedgeExactlyOnce(t *testing.T)   { testRC3HedgeExactlyOnce(t, true, false) }
func TestRC3TripleDataHedgeExactlyOnce(t *testing.T)  { testRC3HedgeExactlyOnce(t, true, true) }
func TestRC3CrossRoleHedgeProtectsPhysicalAccount(t *testing.T) {
	testRC3HedgeExactlyOnce(t, true, false, true)
}
func testRC3HedgeExactlyOnce(t *testing.T, dataHedge, triple bool, isolation ...bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	n, copies := 4, 1
	if triple {
		n, copies = 6, 2
	}
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, n)
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPairGrant(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false), strings.Join(ids, ","))
	for _, p := range []*compactSessionIO{c, s} {
		for _, a := range accounts[1:] {
			cr, client := p.candidate.owner.registry, p.candidate.owner.client
			compactMust(t, p.addAccount(compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), false))
		}
		for i := 0; i < len(p.lanes); i++ {
			compactMust(t, p.writable(ctx, i, false))
		}
	}
	before := make(map[int]int)
	for i := 0; i < len(c.lanes); i++ {
		p, e := c.lanes[i].writer.registry.Proof(c.lanes[i].out)
		compactMust(t, e)
		before[i] = p.Confirmed
	}
	c.tuning.interactiveHedge = true
	c.tuning.dataHedge = dataHedge
	// CONTROL-only hedging is a historical isolated policy; the production
	// combined policy excludes ordinary session pings from speculation.
	c.tuning.priorityReceiptIsolation = dataHedge
	c.tuning.hedgeAccountIsolation = len(isolation) > 0 && isolation[0]
	c.tuning.tripleDataHedge = triple
	c.publishing = make(map[uint64]compactActiveAppend)
	l := &compactApplicationLink{io: c, wake: make(chan struct{}, 1), probes: newCompactProbes()}
	l.updateQuietPolicy(false, false, time.Now())
	c.asyncControl = newCompactAsyncControl(ctx, c, l.wake)
	defer c.asyncControl.stop()
	f, kind, class := v160.Frame{Kind: v160.Ping, Offset: 123}, byte(framePing), compactControlClass
	if dataHedge {
		f = v160.Frame{Kind: v160.Data, Stream: 1, Payload: []byte("echo")}
		kind, class = frameData, compactEstablishedClass
	}
	wire, seq, err := c.channel.Send([]v160.Frame{f})
	compactMust(t, err)
	w := compactApplicationWork{seq: seq, kind: kind, wire: wire, class: class, queuedAt: time.Now()}
	j, err := l.preparePublication(ctx, []compactApplicationWork{w}, nil)
	compactMust(t, err)
	c.publishing[seq] = compactActiveAppend{}
	c.writerBusy[j.lane] = compactWriterApplication
	l.capacity.cellular = true
	l.updateQuietPolicy(true, false, time.Now())
	compactMust(t, l.tryInteractiveHedge(ctx, j))
	if l.hedgeInFlight != 0 {
		t.Fatal("cellular hedge")
	}
	l.capacity.cellular = false
	l.updateQuietPolicy(false, true, time.Now())
	compactMust(t, l.tryInteractiveHedge(ctx, j))
	if l.hedgeInFlight != 0 {
		t.Fatal("hedge during bulk activity")
	}
	l.lastBulkActivity = time.Now().Add(-2 * time.Second)
	l.bufferedBulk.Store(4096)
	l.updateQuietPolicy(false, false, time.Now())
	compactMust(t, l.tryInteractiveHedge(ctx, j))
	if l.hedgeInFlight != 0 {
		t.Fatal("hedge with buffered bulk")
	}
	l.bufferedBulk.Store(0)
	l.lastBulkActivity = time.Now().Add(-2 * time.Second)
	l.updateQuietPolicy(false, false, time.Now())
	protected := ((j.lane &^ 1) + 2) % len(c.lanes)
	l.probes.replies = append(l.probes.replies, compactProbeReply{lane: protected})
	if !dataHedge || c.tuning.hedgeAccountIsolation {
		compactMust(t, l.tryInteractiveHedge(ctx, j))
		if l.hedgeInFlight != 0 {
			t.Fatal("hedge consumed pinned reserve")
		}
	}
	l.probes.replies = nil
	if c.tuning.hedgeAccountIsolation {
		c.writerBusy[protected] = compactWriterReceipt
		compactMust(t, l.tryInteractiveHedge(ctx, j))
		if l.hedgeInFlight != 0 {
			t.Fatal("DATA hedge borrowed a physically busy account")
		}
		delete(c.writerBusy, protected)
	}
	compactMust(t, l.tryInteractiveHedge(ctx, j))
	if l.hedgeInFlight != copies || !c.publishing[seq].hedged {
		t.Fatal("hedge not admitted")
	}
	physical := []int{j.lane}
	seen := map[int]bool{j.lane / 2: true}
	for i, k := range c.writerBusy {
		if k != compactWriterHedge {
			continue
		}
		if seen[i/2] || (i%2 == 1) != dataHedge {
			t.Fatal("not independent physical writer")
		}
		seen[i/2] = true
		physical = append(physical, i)
	}
	if len(physical) != copies+1 {
		t.Fatal("wrong copy count", physical)
	}
	compactMust(t, l.tryInteractiveHedge(ctx, j))
	if l.hedgeInFlight != copies {
		t.Fatal("duplicate hedge")
	}
	l.executePublication(ctx, j)
	compactMust(t, l.completePublication(j))
	delete(c.writerBusy, j.lane)
	for l.hedgeInFlight != 0 {
		_, e := c.asyncControl.collect()
		compactMust(t, e)
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	for _, lane := range physical {
		p, e := c.lanes[lane].writer.registry.Proof(c.lanes[lane].out)
		compactMust(t, e)
		if p.Confirmed != before[lane]+1 || p.Reserved != 0 {
			t.Fatalf("physical charge missing %d %+v", lane, p)
		}
	}
	applied, delivered := 0, 0
	c.onReceipt = func(ids []uint64) error {
		for _, id := range ids {
			if id == seq {
				delivered++
			}
		}
		return nil
	}
	for range 4 {
		_, e := s.poll(ctx, func(fs []v160.Frame) error {
			if len(fs) != 1 || fs[0].Kind != f.Kind || fs[0].Offset != f.Offset || string(fs[0].Payload) != string(f.Payload) {
				return v160.ErrProtocol
			}
			applied++
			return nil
		})
		compactMust(t, e)
		_, e = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, e)
	}
	if applied != 1 || delivered != 1 || c.channel.HasPending(seq) || len(c.pending) != 0 {
		t.Fatalf("logical accounting: applied=%d receipt=%d pending=%d", applied, delivered, len(c.pending))
	}
	for _, lane := range physical {
		p := c.lanes[lane]
		if p.flight != 0 || p.receiptRTT != 0 || p.delivered != 0 || p.independentPublication() || p.ambiguousSent == 0 {
			t.Fatalf("ambiguous receipt trained path %d", lane)
		}
	}
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}

func TestRC3InteractiveHedgeExclusions(t *testing.T) {
	for _, kind := range []byte{frameWindow, frameGap, frameFIN, frameReset} {
		if hedgeEligible(compactApplicationWork{kind: kind, class: compactControlClass}) {
			t.Fatalf("unexpected kind %v", kind)
		}
	}
	if hedgeEligible(compactApplicationWork{kind: frameData, class: compactBulkClass}) || hedgeEligible(compactApplicationWork{kind: frameData, class: compactEstablishedClass, wire: make([]byte, compactShortPayload+257)}) {
		t.Fatal("bulk hedge")
	}
	if !hedgeEligible(compactApplicationWork{kind: frameData, class: compactEstablishedClass, wire: make([]byte, 128)}) {
		t.Fatal("short interactive excluded")
	}
}

func TestRC3IndependentPublicationAfterHedge(t *testing.T) {
	l := compactIOLane{sent: 1024, ambiguousSent: 1024}
	if l.independentPublication() {
		t.Fatal("hedge marked path explored")
	}
	l.sent += 128
	if !l.independentPublication() {
		t.Fatal("real independent publication not counted")
	}
}
