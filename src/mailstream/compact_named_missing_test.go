package mailstream

import (
	"context"
	"errors"
	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
	"path/filepath"
	"testing"
	"time"
)

type compactNamedMissingSession struct{ imapserver.Session }

func (s compactNamedMissingSession) missing(name string) error {
	f, e := v160.ParseFolder(name)
	if e != nil || (f.Type != v160.DataUp && f.Type != v160.DataDown) {
		return nil
	}
	if _, e := s.Session.Status(name, &imap.StatusOptions{}); e != nil {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Mailbox doesn't exist: " + name + " (0.002 + 0.000 + 0.001 secs)."}
	}
	return nil
}
func (s compactNamedMissingSession) Status(name string, o *imap.StatusOptions) (*imap.StatusData, error) {
	if e := s.missing(name); e != nil {
		return nil, e
	}
	return s.Session.Status(name, o)
}
func (s compactNamedMissingSession) Select(name string, o *imap.SelectOptions) (*imap.SelectData, error) {
	if e := s.missing(name); e != nil {
		return nil, e
	}
	return s.Session.Select(name, o)
}
func (s compactNamedMissingSession) List(w *imapserver.ListWriter, ref string, patterns []string, o *imap.ListOptions) error {
	if len(patterns) == 1 && s.missing(patterns[0]) != nil {
		return s.missing(patterns[0])
	}
	return s.Session.List(w, ref, patterns, o)
}
func TestRC9CompactNamedMissingInitialAndSuccessor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session { return compactNamedMissingSession{s} })
	cr := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
	sr := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	client := compactOwner(t, ctx, accounts[0], cr, true)
	server := compactOwner(t, ctx, accounts[0], sr, false)
	lease := compactLease(t, cr, 1)
	for _, slot := range []uint8{0, 1} {
		f := v160.Folder{Key: lease.Key, Type: v160.DataUp, Slot: slot}
		if _, e := server.readCompactMessage(ctx, f, 1, 0, v160.MaxContainer); !errors.Is(e, errCompactNotYetPublished) {
			t.Fatalf("slot %d: %v", slot, e)
		}
		if exists, e := server.compactSlotExists(ctx, f); exists || e != nil {
			t.Fatalf("slot %d exists=%v err=%v", slot, exists, e)
		}
		name, _ := f.Name()
		if e := server.verifyAbsent(name); e == nil {
			t.Fatal("unsafe deletion proof")
		}
		if _, e := server.readCompactMessage(ctx, f, 1, 1, v160.MaxContainer); e == nil || errors.Is(e, errCompactNotYetPublished) {
			t.Fatalf("bound slot disappearance masked: %v", e)
		}
		fl, e := client.create(ctx, lease, v160.DataUp, slot)
		compactMust(t, e)
		_, e = client.publish(ctx, fl, [][]byte{[]byte("record")}, false)
		compactMust(t, e)
		msg, e := server.readCompactMessage(ctx, f, 1, 0, v160.MaxContainer)
		compactMust(t, e)
		if string(msg.body) != "record" {
			t.Fatal("wrong body")
		}
	}
}

func TestRC9CompactNamedMissingFullEndpoint(t *testing.T) {
	testRC5CompactEndpointDevices(t, true, func(s imapserver.Session) imapserver.Session { return compactNamedMissingSession{s} })
}

type inconsistentSlotInventory struct {
	compactNamedMissingSession
	name    string
	entry   string
	listErr error
}

func (s inconsistentSlotInventory) List(w *imapserver.ListWriter, ref string, patterns []string, options *imap.ListOptions) error {
	if len(patterns) == 1 && patterns[0] == s.name[:len(s.name)-1]+"*" {
		if s.entry != "" {
			if err := w.WriteList(&imap.ListData{Mailbox: s.entry}); err != nil {
				return err
			}
		}
		return s.listErr
	}
	return s.compactNamedMissingSession.List(w, ref, patterns, options)
}

func TestFieldDeleteRequiresConsistentCompleteInventory(t *testing.T) {
	f := v160.Folder{Key: v160.Key{User: "a7K9", Session: 42}, Type: v160.DataDown}
	name, err := f.Name()
	compactMust(t, err)
	for _, tc := range []struct {
		name, entry string
		listErr     error
	}{
		{"old slot listed", name, nil},
		{"foreign entry", "INBOX", nil},
		{"partial inventory", "", &imap.Error{Type: imap.StatusResponseTypeNo, Text: "temporarily unavailable"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session {
				return inconsistentSlotInventory{compactNamedMissingSession{s}, name, tc.entry, tc.listErr}
			})
			owner := compactOwner(t, ctx, accounts[0], compactRegistry(t, filepath.Join(t.TempDir(), "state.db")), false)
			if err := owner.auditAbsence(name, true); err == nil {
				t.Fatal("contradictory or incomplete inventory accepted")
			}
		})
	}
}
