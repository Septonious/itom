package mailstream

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

type compactMissingSelectSession struct {
	imapserver.Session
	missing *atomic.Int32
	deny    *atomic.Bool
}

func (s compactMissingSelectSession) Select(name string, o *imap.SelectOptions) (*imap.SelectData, error) {
	if f, e := v160.ParseFolder(name); e == nil && f.Type == v160.ControlDown && f.Slot == 0 {
		if _, e := s.Session.Status(name, &imap.StatusOptions{}); e != nil {
			s.missing.Add(1)
			return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "fixture missing mailbox"}
		}
		if s.deny.Load() {
			return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "fixture denied SELECT"}
		}
	}
	return s.Session.Select(name, o)
}

func TestRC5CompactBootstrapWaitsForPeerFolder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var missing atomic.Int32
	var deny atomic.Bool
	accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session {
		return compactMissingSelectSession{s, &missing, &deny}
	})
	client := compactOwner(t, ctx, accounts[0], compactRegistry(t, filepath.Join(t.TempDir(), "client.db")), true)
	server := compactOwner(t, ctx, accounts[0], compactRegistry(t, filepath.Join(t.TempDir(), "server.db")), false)
	key := bytes.Repeat([]byte{0x42}, 32)
	c, err := beginCompactClient(ctx, client, "a7K9", key)
	compactMust(t, err)
	if err := c.sendReady(ctx); !errors.Is(err, errCompactNotYetPublished) || missing.Load() != 0 {
		t.Fatalf("premature SELECT or fatal error: %v, missing SELECTs=%d", err, missing.Load())
	}
	s, err := acceptCompactBootstrap(ctx, server, c.out.Folder, key)
	compactMust(t, err)
	deny.Store(true)
	if err := c.sendReady(ctx); err == nil || errors.Is(err, errCompactNotYetPublished) {
		t.Fatalf("SELECT failure on existing folder suppressed: %v", err)
	}
	deny.Store(false)
	compactMust(t, c.sendReady(ctx))
	compactMust(t, s.confirmReady(ctx, func(v160.Key) ([]byte, func(), error) { return []byte("grant-a"), func() {}, nil }))
	compactMust(t, c.finishReady(ctx, func([]byte) error { return nil }))
	if c.phase != compactActive || s.phase != compactActive || missing.Load() != 0 {
		t.Fatal("bootstrap did not complete cleanly")
	}
}
