package mailstream

import (
	"context"
	"itom.local/mailstream/v160"
	"path/filepath"
	"testing"
	"time"
)

func TestRC3SmallLiteralBound(t *testing.T) {
	for n := 0; n <= 4096; n++ {
		body := make([]byte, n)
		for i := range body {
			body[i] = byte(i%255 + 1)
		}
		if compactSmallLiteral(body) && len(encodeMail(body)) > 4096 {
			t.Fatalf("underbound %d", n)
		}
	}
	if !compactSmallLiteral(make([]byte, 128)) || compactSmallLiteral(make([]byte, 4096)) {
		t.Fatal("wrong bound")
	}
}

func TestRC3InteractivePiggybackPreservesPhysicalAndLogicalCredit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPair(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false))
	// The peer has a real pending record; the receipt must retire it only
	// after the combined authenticated publication has been read.
	_, receipt, e := s.channel.Send([]v160.Frame{{Kind: v160.Ping, Offset: 999}})
	compactMust(t, e)
	c.receipts[receipt] = struct{}{}
	c.tuning.interactivePiggyback, c.tuning.feedbackPiggyback = true, true
	l := &compactApplicationLink{io: c, wake: make(chan struct{}, 1)}
	c.asyncControl = newCompactAsyncControl(ctx, c, l.wake)
	defer c.asyncControl.stop()
	c.publishing = make(map[uint64]compactActiveAppend)
	wire, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("echo")}})
	compactMust(t, e)
	j, e := l.preparePublication(ctx, []compactApplicationWork{{seq: seq, wire: wire, class: compactEstablishedClass, queuedAt: time.Now()}}, nil)
	compactMust(t, e)
	if j == nil || len(j.feedback) != 1 || j.feedback[0] != receipt || len(c.receipts) != 0 || !compactSmallLiteral(j.body) || j.lane%2 != 0 {
		t.Fatal("interactive feedback not packed")
	}
	c.publishing[seq] = compactActiveAppend{}
	before, e := c.lanes[j.lane].writer.registry.Proof(c.lanes[j.lane].out)
	compactMust(t, e)
	l.executePublication(ctx, j)
	compactMust(t, l.completePublication(j))
	after, e := c.lanes[j.lane].writer.registry.Proof(c.lanes[j.lane].out)
	compactMust(t, e)
	if after.Confirmed != before.Confirmed+1 {
		t.Fatal("unexpected physical publication count")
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
	if applied != 1 || s.channel.HasPending(receipt) || c.channel.HasPending(seq) {
		t.Fatalf("logical credit leak: applied=%d", applied)
	}
	c.asyncControl.stop()
	c.asyncControl = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
