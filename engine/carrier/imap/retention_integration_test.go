package imap

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
)

func fixtureOwner(t *testing.T, cfg TLSConfig) *Mailbox {
	t.Helper()
	m, e := ConnectTLS(context.Background(), cfg, "test-user", "test-password")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { m.Close() })
	return m
}
func fixtureSlot(t *testing.T, m *Mailbox) retention.Slot {
	t.Helper()
	s, e := m.Inspect(context.Background(), "fixture-retention")
	if e != nil || s.Messages != 0 {
		t.Fatalf("fixture inventory: %+v %v", s, e)
	}
	return retention.Slot{Folder: s.Mailbox, Session: "test-session", Direction: "up", Generation: 1, Validity: s.Validity}
}
func TestMailboxRetentionCommittedGeneration(t *testing.T) {
	cfg, _ := tlsFixture(t)
	reader, writer := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	slot := fixtureSlot(t, reader)
	limits := retention.Limits{Bytes: 64 << 20, Reserve: 512 << 10, Slots: 4, Records: 512}
	l, e := retention.New("fixture-account", limits, func(retention.Snapshot) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	if e = l.Open(slot); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var total uint64
	for i := 0; i < retention.GenerationMessages; i++ {
		want := message(i)
		id, e := l.Reserve(slot, uint64(len(want)), false)
		if e != nil {
			t.Fatal(e)
		}
		ref, e := writer.Append(ctx, slot.Folder, want)
		if e != nil || ref.Validity != slot.Validity || ref.Mailbox != slot.Folder {
			t.Fatalf("APPEND ref: %+v %v", ref, e)
		}
		got, e := reader.Read(ctx, ref)
		if e != nil || !bytes.Equal(got, want) {
			t.Fatalf("message %d verification failed: %v", i, e)
		}
		if e = l.Receive(slot, id, uint32(ref.UID)); e != nil {
			t.Fatal(e)
		}
		if e = l.Confirm(slot, id, uint32(ref.UID)); e != nil {
			t.Fatal(e)
		}
		total += uint64(len(want))
	}
	if e = l.Retire(slot); e != nil {
		t.Fatal(e)
	}
	c, e := l.Eligible(slot)
	if e != nil || c.Bytes != total || len(c.UIDs) != retention.GenerationMessages {
		t.Fatalf("eligibility: %+v %v", c, e)
	}
	s, e := reader.Inspect(ctx, slot.Folder)
	if e != nil || s.Messages != retention.GenerationMessages {
		t.Fatalf("mail inventory: %+v %v", s, e)
	}
	if e = l.Release(retention.EmptyAudit{Collection: c, ObservedValidity: s.Validity, Remaining: s.Messages, TagsOK: true}); e == nil {
		t.Fatal("nonempty mailbox refunded")
	}
	if len(l.Snapshot().Generations) != 1 {
		t.Fatal("ownership lost")
	}
	inbox, e := reader.Inspect(ctx, "INBOX")
	if e != nil || inbox.Messages != 0 {
		t.Fatalf("unrelated mailbox changed: %+v %v", inbox, e)
	}
}
func TestMailboxRetentionAmbiguousCommitAfterRestart(t *testing.T) {
	var count atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &count, func() bool { return true }}
	})
	reader, writer := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	slot := fixtureSlot(t, reader)
	want := message(88)
	limits := retention.Limits{Bytes: uint64(len(want)) + 1, Reserve: 1, Slots: 1, Records: 128}
	p := filepath.Join(t.TempDir(), "account.db")
	s, e := retention.OpenDiskStore(p, "fixture-account", limits, true, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	l := s.Ledger()
	if e = l.Open(slot); e != nil {
		t.Fatal(e)
	}
	id, e := l.Reserve(slot, uint64(len(want)), false)
	if e != nil {
		t.Fatal(e)
	}
	ref, e := writer.Append(context.Background(), slot.Folder, want)
	if !errors.Is(e, ErrAppendUncertain) || ref != (Reference{}) {
		t.Fatalf("unexpected result %v %v", ref, e)
	}
	if count.Load() != 1 {
		t.Fatal("unexpected physical writes")
	}
	obs, e := reader.Inspect(context.Background(), slot.Folder)
	if e != nil || obs.Messages != 1 {
		t.Fatalf("commit not observed: %+v %v", obs, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	restored, e := retention.OpenDiskStore(p, "fixture-account", limits, false, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer restored.Close()
	r := restored.Ledger()
	rec := r.Snapshot().Generations[0].Records[0]
	if rec.ID != id || rec.Terminal || rec.Received || rec.Bytes != uint64(len(want)) {
		t.Fatalf("wrong durable record %+v", rec)
	}
	if _, e = r.Reserve(slot, 1, false); !errors.Is(e, retention.ErrCapacity) {
		t.Fatalf("unknown write refunded: %v", e)
	}
	if _, e = r.Eligible(slot); e == nil {
		t.Fatal("unknown write eligible for collection")
	}
	if count.Load() != 1 {
		t.Fatal("unknown write retried")
	}
}
