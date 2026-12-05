package mailstream

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"itom.local/mailstream/v160"
)

func TestRC4QuietPollingPreservesFastPath(t *testing.T) {
	tune := compactDefaultTuning()
	if tune.quietControlNotifications || !tune.auditedQuietNotifications || !tune.quietOnlyCombined || !tune.batchLedger || !tune.feedbackPiggyback || !tune.receiptPipeline || !tune.hedgeAccountIsolation || !tune.controlPipeline || !tune.applicationPipeline || !tune.tripleDataHedge {
		t.Fatal("RC4 must isolate only quiet discovery, not revert other RC3 gains")
	}
	l := &compactApplicationLink{io: &compactSessionIO{tuning: tune}}
	now := time.Now()
	l.updateQuietPolicy(false, false, now)
	if l.quietReadNotifications(false, now) || !l.io.fastPolicy(tune.controlPipeline) {
		t.Fatal("quiet polling must be independent of combined fast-path admission")
	}
	l.updateQuietPolicy(false, true, now)
	if l.io.fastPolicy(tune.controlPipeline) || l.quietReadNotifications(false, now) {
		t.Fatal("bulk path not restored")
	}
	l.updateQuietPolicy(true, false, now.Add(2*time.Second))
	if l.io.fastPolicy(tune.controlPipeline) || l.quietReadNotifications(true, now.Add(2*time.Second)) {
		t.Fatal("cellular guard not retained")
	}
}

// Exercise a queued EXISTS on a selected but non-idling reader. Polling still
// audits with NOOP, validates ownership, and advances only on a verified FETCH.
func TestRC4PollingDiscoversQueuedInventory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "writer.db"))
	w := compactOwner(t, ctx, accounts[0], reg, true)
	r := compactOwner(t, ctx, accounts[0], compactRegistry(t, filepath.Join(t.TempDir(), "reader.db")), false)
	f, err := w.create(ctx, compactLease(t, reg, 1), v160.ControlUp, 0)
	compactMust(t, err)
	proof, err := reg.Proof(f)
	compactMust(t, err)
	if _, err := r.readCompactRange(ctx, f.Folder, 1, proof.UIDValidity, v160.MaxContainer, true, 1); !errors.Is(err, errCompactNotYetPublished) {
		t.Fatal("initial empty inventory", err)
	}
	body := []byte("poll audited inventory")
	_, err = w.publish(ctx, f, [][]byte{body}, false)
	compactMust(t, err)
	rows, err := r.readCompactRange(ctx, f.Folder, 1, proof.UIDValidity, v160.MaxContainer, true, 1)
	compactMust(t, err)
	if len(rows) != 1 || !bytes.Equal(rows[0].body, body) || r.anchorSeq != 1 || r.anchorUID != rows[0].uid {
		t.Fatal("poll failed to return validated pending message", rows)
	}
	if _, err := r.readCompactRange(ctx, f.Folder, 2, proof.UIDValidity, v160.MaxContainer, true, 1); !errors.Is(err, errCompactNotYetPublished) || r.anchorSeq != 1 {
		t.Fatal("empty poll advanced cursor", err)
	}
	if _, err := r.readCompactRange(ctx, f.Folder, 2, proof.UIDValidity+1, v160.MaxContainer, true, 1); !errors.Is(err, v160.ErrConflict) {
		t.Fatal("stale UIDVALIDITY accepted", err)
	}
	trace := r.trace.snapshot()
	if trace["noop"].Count == 0 || trace["idle_enter"].Count != 0 {
		t.Fatal("unexpected reader commands", trace)
	}
}
