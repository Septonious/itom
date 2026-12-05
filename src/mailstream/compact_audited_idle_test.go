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

// A message appended while the reader is selected but NOT idling can sit in
// the server's pending EXISTS queue. IDLE continuation alone is not evidence
// that the provider delivered that queued notification. Exercise actual TLS
// commands with a deliberately long watchdog so the audit must discover it.
func TestRC3AuditedIdleDiscoversQueuedInventory(t *testing.T) {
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
	body := []byte("audited quiet inventory")
	_, err = w.publish(ctx, f, [][]byte{body}, false)
	compactMust(t, err)
	before := time.Now()
	rows, err := r.readCompactRange(ctx, f.Folder, 1, proof.UIDValidity, v160.MaxContainer, true, 1, compactIdleRead{audit: true, hold: 2 * time.Second})
	compactMust(t, err)
	elapsed := time.Since(before)
	t.Logf("queued EXISTS recovered in %s", elapsed)
	if len(rows) != 1 || !bytes.Equal(rows[0].body, body) || elapsed >= time.Second || r.anchorSeq != 1 || r.anchorUID != rows[0].uid {
		t.Fatal("audit did not return validated pending message", rows, elapsed)
	}
	// No duplicate message or cursor advancement on the next empty read.
	if _, err := r.readCompactRange(ctx, f.Folder, 2, proof.UIDValidity, v160.MaxContainer, true, 1, compactIdleRead{audit: true, hold: 25 * time.Millisecond}); !errors.Is(err, errCompactNotYetPublished) {
		t.Fatal("empty audit changed inventory", err)
	}
	if r.anchorSeq != 1 {
		t.Fatal("empty audit advanced cursor")
	}
	// Compare the previous policy on the same connection and pending-update
	// boundary. The earlier un-audited notification reader waited for its
	// repair watchdog even though the message was already committed.
	_, err = w.publish(ctx, f, [][]byte{body}, false)
	compactMust(t, err)
	before = time.Now()
	rows, err = r.readCompactRange(ctx, f.Folder, 2, proof.UIDValidity, v160.MaxContainer, true, 1, compactIdleRead{hold: 120 * time.Millisecond})
	compactMust(t, err)
	oldElapsed := time.Since(before)
	t.Logf("old notification path recovered queued EXISTS in %s", oldElapsed)
	if len(rows) != 1 || r.anchorSeq != 2 || oldElapsed < 100*time.Millisecond {
		t.Fatal("fixture did not reproduce the missed-notification window", oldElapsed)
	}

	// A caller cannot adopt a selected generation with a different validity.
	if _, err := r.readCompactRange(ctx, f.Folder, 3, proof.UIDValidity+1, v160.MaxContainer, true, 1, compactIdleRead{audit: true, hold: 25 * time.Millisecond}); !errors.Is(err, v160.ErrConflict) {
		t.Fatal("stale UIDVALIDITY accepted", err)
	}
}

func TestRC3AuditedQuietCarrier(t *testing.T) {
	tune := compactDefaultTuning()
	tune.useCurrentRuntime = true
	tune.quietControlNotifications, tune.quietOnlyCombined, tune.interruptibleQuietNotifications, tune.auditedQuietNotifications = true, true, true, true
	tune.controlPipeline, tune.priorityReceiptIsolation, tune.setupOnControl = true, true, true
	tune.interactiveHedge, tune.dataHedge, tune.responseIsolation, tune.applicationPipeline, tune.tripleDataHedge = true, true, true, true, true
	runCompactCarrierWithSkew(t, tune, 2<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}
