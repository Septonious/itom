package mailstream

import (
	"context"
	"errors"
	"github.com/emersion/go-imap/v2"
	"itom.local/mailstream/v160"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRC3ApplicationPipelineAdmission(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccountsCaps(t, true, false, nil, nil, 6, imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}, imap.CapUIDPlus: {}, imap.CapLiteralMinus: {}})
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
	c.tuning.applicationPipeline, c.tuning.controlPipeline = true, true
	c.writerBusy = make(map[int]compactWriterWork)
	l := &compactApplicationLink{io: c, probes: newCompactProbes()}
	// Exercise the real quiet-epoch admission policy.
	l.updateQuietPolicy(false, false, time.Now())
	for i := 0; i < len(c.lanes); i += 2 {
		c.writerBusy[i] = compactWriterFeedback
	}
	delete(c.writerBusy, 0)
	c.claimPublicationWriter(0, compactWriterApplication, true)
	c.lanes[0].publicationClass = compactEstablishedClass
	wire, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("short")}})
	compactMust(t, e)
	work := []compactApplicationWork{{seq: seq, kind: frameData, wire: wire, class: compactEstablishedClass}}
	j, e := l.preparePublication(ctx, work, nil)
	compactMust(t, e)
	if j.lane != 0 || !c.pipelineEligible(j.lane, j.body) {
		t.Fatal("wrong shared lane")
	}
	l.probes.replies = []compactProbeReply{{lane: 0}}
	if _, e = l.preparePublication(ctx, work, nil); !errors.Is(e, v160.ErrCapacity) {
		t.Fatal("queued reply not protected", e)
	}
	l.probes.replies = nil
	c.claimPublicationWriter(0, compactWriterApplication, true)
	if _, e = l.preparePublication(ctx, work, nil); !errors.Is(e, v160.ErrCapacity) {
		t.Fatal("third tag admitted", e)
	}
	c.releasePublicationWriter(0, true)
	c.releasePublicationWriter(0, true)
	c.writerBusy = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
