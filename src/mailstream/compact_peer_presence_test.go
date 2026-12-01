package mailstream

import (
	"context"
	"errors"
	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type compactGenericNOSession struct {
	imapserver.Session
	deny *atomic.Bool
}

func (s compactGenericNOSession) Status(name string, o *imap.StatusOptions) (*imap.StatusData, error) {
	d, e := s.Session.Status(name, o)
	if f, err := v160.ParseFolder(name); err == nil && f.Type == v160.DataUp && f.Slot == 1 && (e != nil || s.deny.Load()) {
		return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Mailbox doesn't exist"}
	}
	return d, e
}
func (s compactGenericNOSession) Select(name string, o *imap.SelectOptions) (*imap.SelectData, error) {
	if f, err := v160.ParseFolder(name); err == nil && f.Type == v160.DataUp && f.Slot == 1 {
		if _, e := s.Status(name, &imap.StatusOptions{}); e != nil {
			return nil, e
		}
	}
	return s.Session.Select(name, o)
}
func TestRC8CompactGenericNOReadSide(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var deny atomic.Bool
	accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session { return compactGenericNOSession{s, &deny} })
	cr := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
	sr := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	client := compactOwner(t, ctx, accounts[0], cr, true)
	server := compactOwner(t, ctx, accounts[0], sr, false)
	lease := compactLease(t, cr, 1)
	f := v160.Folder{Key: lease.Key, Type: v160.DataUp, Slot: 1}
	if exists, e := server.compactSlotExists(ctx, f); e != nil || exists {
		t.Fatalf("missing successor: exists=%v err=%v", exists, e)
	}
	if _, e := server.readCompactMessage(ctx, f, 1, 0, v160.MaxContainer); !errors.Is(e, errCompactNotYetPublished) {
		t.Fatalf("missing new read: %v", e)
	}
	fl, e := client.create(ctx, lease, v160.DataUp, 1)
	compactMust(t, e)
	_, e = client.publish(ctx, fl, [][]byte{[]byte("record")}, false)
	compactMust(t, e)
	if exists, e := server.compactSlotExists(ctx, f); e != nil || !exists {
		t.Fatalf("existing successor: %v %v", exists, e)
	}
	msg, e := server.readCompactMessage(ctx, f, 1, 0, v160.MaxContainer)
	compactMust(t, e)
	if string(msg.body) != "record" {
		t.Fatal("wrong payload")
	}
	deny.Store(true)
	if _, e := server.compactSlotExists(ctx, f); e == nil {
		t.Fatal("masked existing folder error")
	}
	if _, e := server.readCompactMessage(ctx, f, 1, 0, v160.MaxContainer); e == nil || errors.Is(e, errCompactNotYetPublished) {
		t.Fatalf("masked existing SELECT error: %v", e)
	}
	name, _ := f.Name()
	if e := server.verifyAbsent(name); e == nil {
		t.Fatal("generic NO accepted as deletion proof")
	}
}
