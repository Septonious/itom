package mailstream

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"itom.local/mailstream/v160"
)

func TestCompactAuthenticatedAccountCeiling(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	srv := compactOwner(t, ctx, accounts[0], compactRegistry(t, filepath.Join(t.TempDir(), "server.db")), false)
	cli := compactOwner(t, ctx, accounts[0], compactRegistry(t, filepath.Join(t.TempDir(), "client.db")), true)
	psk := bytes.Repeat([]byte{0x41}, 32)
	c, err := beginCompactClient(ctx, cli, "a7K9", psk)
	compactMust(t, err)
	c.requestedMax = 10
	s, err := acceptCompactBootstrap(ctx, srv, c.out.Folder, psk)
	compactMust(t, err)
	compactMust(t, c.sendReady(ctx))
	compactMust(t, s.confirmReadyWithLimit(ctx, func(key v160.Key, requested int) ([]byte, int, func(), error) {
		if key != c.lease.Key || requested != 10 {
			t.Fatal("wrong authenticated request")
		}
		return []byte("grant-a,grant-b"), 8, func() {}, nil
	}))
	compactMust(t, c.finishReady(ctx, func(raw []byte) error {
		if string(raw) != "grant-a,grant-b" {
			return v160.ErrProtocol
		}
		return nil
	}))
	if c.maxAccounts != 8 || s.maxAccounts != 8 {
		t.Fatal("negotiated ceiling mismatch")
	}
}

func TestCompactClientRejectsGrantAboveNegotiatedCeiling(t *testing.T) {
	r := &liveRoster{maximum: 1, configs: map[string]MailAccount{"a": {ID: "a"}, "b": {ID: "b"}}}
	io := &compactSessionIO{grant: map[string]bool{"a": true}}
	if err := r.receive(&Session{}, io, v160.Frame{Kind: v160.Grant, Offset: 1, Payload: []byte("b")}); err == nil {
		t.Fatal("client accepted grant above negotiated ceiling")
	}
}
