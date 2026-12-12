package imap

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// The scheduler times out after a confirmed APPEND. Only the storage owner
// and reader restart here. The application window stays live throughout.
// Reconstruct the reference from durable facts and verify the actual body
// before recording a local fixture receipt. No new APPEND is permitted.
func TestFlightDelayedReceiptAfterLedgerRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg, _ := tlsFixture(t)
	writer := fixtureOwner(t, cfg)
	slot := fixtureSlot(t, writer)
	msg := fixtureText(1, bodyBytes)
	limits := retention.Limits{Bytes: uint64(len(msg)), Slots: 1, Records: retention.GenerationMessages}
	path := filepath.Join(t.TempDir(), "late.db")
	open := func(create bool) *retention.DiskStore {
		t.Helper()
		store, err := retention.OpenDiskStore(path, "fixture-account", limits, create, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		return store
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	store := open(true)
	ledger := store.Ledger()
	check(ledger.Open(slot))
	credit, err := session.NewSendCredit(bodyBytes)
	check(err)
	_, err = credit.Reserve(bodyBytes)
	check(err)
	f, err := conductor.NewResponsiveFlight(1, 0, conductor.Config{
		Accounts: 1, Unit: bodyBytes, Ceiling: bodyBytes, Target: 200 * time.Millisecond,
	})
	check(err)
	ticket, _, err := f.BeginPaced(1, estimate.Upload, 0, bodyBytes, 0)
	check(err)
	id, err := ledger.Reserve(slot, uint64(len(msg)), false)
	check(err)
	ref, err := writer.Append(ctx, slot.Folder, msg)
	check(err)
	if ref.Validity != slot.Validity || ref.Mailbox != slot.Folder {
		t.Fatal("wrong mailbox")
	}
	check(ledger.Confirm(slot, id, uint32(ref.UID)))
	check(credit.Published(bodyBytes))
	check(f.Finish(ticket, 3*time.Second, estimate.Timeout))
	check(store.Close())
	if !errors.Is(ledger.Receive(slot, id, uint32(ref.UID)), retention.ErrState) {
		t.Fatal("closed owner accepted a late callback")
	}

	restored := open(false)
	active := restored.Ledger()
	g := active.Snapshot().Generations[0]
	r := g.Records[0]
	if g.Slot != slot || !r.Terminal || r.Received || r.ID != id || r.UID != uint32(ref.UID) || r.Bytes != limits.Bytes {
		t.Fatal("lost reservation")
	}
	reader := fixtureOwner(t, cfg)
	observed, err := reader.Inspect(ctx, g.Slot.Folder)
	check(err)
	if observed.Validity != g.Slot.Validity || observed.Messages != 1 {
		t.Fatal("unexpected mailbox inventory")
	}
	stale := slot
	stale.Validity++
	if !errors.Is(active.Receive(stale, id, r.UID), retention.ErrEvidence) {
		t.Fatal("wrong validity accepted")
	}
	got, err := reader.Read(ctx, Reference{Mailbox: g.Slot.Folder, Validity: g.Slot.Validity, UID: protocol.UID(r.UID)})
	check(err)
	if !bytes.Equal(got, fixtureText(1, bodyBytes)) {
		t.Fatal("wrong message")
	}
	check(active.Receive(slot, id, r.UID))
	check(active.Receive(slot, id, r.UID))
	check(credit.Received(bodyBytes))
	if credit.Status().Available != 0 {
		t.Fatal("receipt returned application credit")
	}
	if !errors.Is(f.Finish(ticket, 4*time.Second, estimate.Measured), conductor.ErrTicket) {
		t.Fatal("late scheduler credit")
	}
	check(credit.Consumed(bodyBytes))
	if credit.Status().Available != bodyBytes {
		t.Fatal("consumption failed to release application credit")
	}
	check(restored.Close())
	final := open(false).Ledger()
	if _, err = final.Reserve(slot, 1, false); !errors.Is(err, retention.ErrCapacity) {
		t.Fatal("storage refunded", err)
	}
	records := final.Snapshot().Generations[0].Records
	if len(records) != 1 || !records[0].Received || records[0].ReceiptUID != r.UID {
		t.Fatal("late receipt not durable")
	}
}
