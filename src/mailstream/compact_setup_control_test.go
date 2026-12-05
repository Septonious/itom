package mailstream

import (
	"context"
	"itom.local/mailstream/v160"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRC3SetupControlBounded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 6)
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
		for i := range p.lanes {
			compactMust(t, p.writable(ctx, i, false))
		}
	}
	c.tuning.setupOnControl = true
	l := &compactApplicationLink{io: c}
	for _, tc := range []struct {
		n              int
		cellular, busy bool
		wantControl    bool
	}{{128, false, false, true}, {4096, false, false, false}, {128, true, false, false}, {128, false, true, false}} {
		l.capacity.cellular = tc.cellular
		l.updateQuietPolicy(tc.cellular, false, time.Now())
		c.writerBusy = make(map[int]compactWriterWork)
		if tc.busy {
			for i := 4; i < len(c.lanes); i += 2 {
				c.writerBusy[i] = compactWriterApplication
			}
		}
		wire, seq, e := c.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: make([]byte, tc.n)}})
		compactMust(t, e)
		j, e := l.preparePublication(ctx, []compactApplicationWork{{seq: seq, wire: wire, class: compactSetupClass}}, nil)
		compactMust(t, e)
		if j == nil || (j.lane%2 == 0) != tc.wantControl || tc.wantControl && (j.lane < 4 || len(encodeMail(j.body)) > 4096) {
			t.Fatalf("unexpected placement %+v lane=%d", tc, j.lane)
		}
	}
	c.writerBusy = nil
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}
