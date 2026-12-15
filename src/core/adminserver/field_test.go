package adminserver

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"itom.local/core/mailbox"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"itom.local/core/adminapi"
	"itom.local/core/servercfg"
	"itom.local/core/wire"
)

func TestFieldAdminPermissionAndTrace(t *testing.T) {
	state := t.TempDir()
	cfg, err := servercfg.New("fixture")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := cfg.AddUser("admin")
	if err != nil {
		t.Fatal(err)
	}
	regular, err := cfg.AddUser("viewer")
	if err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{"a", "b"} {
		if _, err := cfg.AddAccount(mailbox.Config{Host: "imap.example.invalid", Username: login, Port: 993, TLS: "tls", Password: "fixture"}); err != nil {
			t.Fatal(err)
		}
	}
	db := filepath.Join(state, "server.db")
	if err = servercfg.Update(db, func(c *servercfg.Config) error { *c = cfg; return nil }); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(state, "tunnel-server")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, ".transport-trace.jsonl.epoch"), []byte("1234567890123456"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "transport-trace.jsonl"), []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	s := New(ctx, state)
	defer s.Close()
	target := wire.Connect{Host: adminapi.Host, Port: adminapi.Port}
	checkDenied := func(u servercfg.User) {
		t.Helper()
		conn, handled, err := s.Dial(ctx, u, target)
		if conn != nil {
			conn.Close()
		}
		if !handled || conn != nil || err == nil {
			t.Fatal("unexpected privileged connection")
		}
	}
	checkDenied(regular)
	call := func(t *testing.T, req adminapi.Request) adminapi.Response {
		t.Helper()
		conn, handled, err := s.Dial(ctx, owner, target)
		if err != nil || !handled {
			t.Fatal("open admin", err)
		}
		raw, err := json.Marshal(req)
		if err != nil {
			conn.Close()
			t.Fatal(err)
		}
		response, err := adminapi.Call(ctx, conn, raw, owner.Key)
		if err != nil || !response.OK {
			t.Fatal("admin response", response.Error, err)
		}
		return response
	}
	quick := call(t, adminapi.Request{Operation: "profile_quick", UID: regular.ID})
	if !strings.HasPrefix(quick.Text, "itom://import#e3.") || quick.UnlockKey != "" {
		t.Fatal("one-tap export must use the dedicated bearer format")
	}
	invite := call(t, adminapi.Request{Operation: "profile", UID: regular.ID})
	if !strings.HasPrefix(invite.Text, "itom://import#e2.") || len(invite.UnlockKey) != 43 || strings.Contains(invite.Text, invite.UnlockKey) {
		t.Fatal("admin export must split ciphertext and key")
	}
	status := call(t, adminapi.Request{Operation: "status"}).Status
	if status == nil || !status.Admin || status.CurrentUID != owner.ID || len(status.Users) != 2 {
		t.Fatal("wrong status")
	}
	start := call(t, adminapi.Request{Operation: "diagnostics_export"})
	part := call(t, adminapi.Request{Operation: "diagnostics_chunk", ID: start.ID})
	if part.ID != start.ID || part.Total != int64(len(part.Data)) {
		t.Fatal("wrong trace snapshot")
	}
	archive, err := zip.NewReader(bytes.NewReader(part.Data), part.Total)
	if err != nil || len(archive.File) < 2 {
		t.Fatal("incomplete server trace", err)
	}
	t.Run("negotiated trace ranges", func(t *testing.T) {
		// Incompressible synthetic rows exercise multiple ranges under the
		// actual authenticated RPC response limit.
		var rows bytes.Buffer
		random := rand.New(rand.NewSource(42))
		payload := make([]byte, 48<<10)
		for i := 0; i < 12; i++ {
			_, _ = random.Read(payload)
			fmt.Fprintf(&rows, "{\"SampledAtMS\":%d,\"sample\":%q}\n", time.Now().UnixMilli(), base64.StdEncoding.EncodeToString(payload))
		}
		if err := os.WriteFile(filepath.Join(dir, "transport-trace.jsonl"), rows.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		start := call(t, adminapi.Request{Operation: "diagnostics_export", Text: "ranges-v1"})
		if start.Offset == nil || *start.Offset != 0 || len(start.Data) != initialTraceChunk || start.Total <= maxTraceChunk || start.ChunkBytes != maxTraceChunk {
			t.Fatal("bad negotiated header")
		}
		var archive bytes.Buffer
		archive.Write(start.Data)
		for int64(archive.Len()) < start.Total {
			offset := int64(archive.Len())
			part := call(t, adminapi.Request{Operation: "diagnostics_chunk", ID: start.ID, Offset: offset, Length: start.ChunkBytes})
			if part.ID != start.ID || part.Offset == nil || *part.Offset != offset || part.Total != start.Total || int64(len(part.Data)) != min(int64(start.ChunkBytes), start.Total-offset) {
				t.Fatal("invalid range")
			}
			archive.Write(part.Data)
		}
		if fmt.Sprintf("%x", sha256.Sum256(archive.Bytes())) != start.SHA256 {
			t.Fatal("digest mismatch")
		}
		for _, q := range []adminapi.Request{
			{Operation: "diagnostics_chunk", ID: start.ID, Length: maxTraceChunk + 1},
			{Operation: "diagnostics_chunk", ID: start.ID, Offset: start.Total + 1, Length: 1},
			{Operation: "diagnostics_chunk", ID: start.ID, Length: -1},
		} {
			if got := s.Execute(ctx, owner, q); got.OK {
				t.Fatal("unsafe range accepted")
			}
		}
		if err := os.WriteFile(filepath.Join(dir, ".transport-trace.jsonl.epoch"), []byte("fedcba0987654321"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := s.Execute(ctx, owner, adminapi.Request{Operation: "diagnostics_chunk", ID: start.ID, Length: initialTraceChunk}); got.OK {
			t.Fatal("retired snapshot readable")
		}
	})
	if err = servercfg.Update(db, func(c *servercfg.Config) error { c.Users[0].Enabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	checkDenied(owner)
	if got := s.Execute(ctx, owner, adminapi.Request{Operation: "diagnostics_chunk", ID: start.ID}); got.OK || got.Error != "ADMIN_ACCESS_DENIED" {
		t.Fatal("revocation not enforced")
	}
}
