package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"os"
	"path/filepath"
	"testing"

	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
)

func fieldFixture() []servercfg.Account {
	var accounts []servercfg.Account
	for i := 1; i <= 15; i++ {
		accounts = append(accounts, servercfg.Account{ID: fmt.Sprintf("a%02d", i), Mail: mailbox.Config{Host: "imap.example.invalid", Port: 993, TLS: "tls", Username: fmt.Sprintf("a%d@example.invalid", i), Password: "fixture-not-a-secret"}})
	}
	return accounts
}
func TestRC5FieldConfigIsolatedAndBound(t *testing.T) {
	accounts := fieldFixture()
	a, err := fieldConfig("fixture", accounts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := fieldConfig("fixture", accounts)
	if err != nil {
		t.Fatal(err)
	}
	if a.Server == b.Server || a.Users[0].Key == b.Users[0].Key || fieldBinding(a, true) == fieldBinding(a, false) {
		t.Fatal("identity or egress reused")
	}
	old := fieldBinding(a, false)
	a.DiagnosticsMode = "off"
	if fieldBinding(a, false) != old {
		t.Fatal("diagnostics changed immutable binding")
	}
	a.Accounts = append([]servercfg.Account(nil), a.Accounts...)
	a.Accounts[0].Mail.Username = "different@example.invalid"
	if fieldBinding(a, false) == old {
		t.Fatal("pool edit did not change binding")
	}
	if _, err = fieldConfig("fixture", accounts[:8]); err == nil {
		t.Fatal("accepted wrong pool")
	}
	if _, err = fieldValidateState(t.TempDir()); err == nil {
		t.Fatal("accepted external state")
	}
}
func TestRC5FieldPoolAuditRejectsOldNamespaces(t *testing.T) {
	if err := fieldCheckFolders([]mailbox.Folder{{Name: "INBOX"}, {Name: "Sent"}}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"itom-old-up-session-v2", "ITOM-unknown-CU", "Archive/itom-old"} {
		if err := fieldCheckFolders([]mailbox.Folder{{Name: n}}); err == nil {
			t.Fatal("unowned namespace accepted")
		}
	}
}
func TestRC5FieldImportOnlyAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pool.json")
	raw, _ := json.Marshal(map[string]any{"provider": "fixture", "accounts": fieldFixture(), "server": "old", "user": map[string]any{"key": "old"}})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	p, a, err := fieldReadPool(path)
	if err != nil || p != "fixture" || len(a) != 15 {
		t.Fatalf("pool read: %v", err)
	}
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err = fieldReadPool(path); err == nil {
		t.Fatal("public credentials accepted")
	}
	if err = fieldInit(context.Background(), t.TempDir(), path, "", true, true); err == nil {
		t.Fatal("external field state accepted")
	}
}
func TestRC5FieldRejectsProductionCommands(t *testing.T) {
	for _, cmd := range []string{"install", "update-from-tmp", "uninstall", "menu", "admin-guard", "imap-check"} {
		if err := run([]string{cmd}); err == nil {
			t.Fatalf("production command accepted: %s", cmd)
		}
	}
}

func TestRC5FieldReadDBAndExportAndroid(t *testing.T) {
	c, err := fieldConfig("fixture", fieldFixture())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "source.db")
	// Inject a modern four-character user and extra config fields in a raw
	// source DB. The field importer must use only account settings.
	db, err := bolt.Open(path, 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"provider": "fixture", "accounts": c.Accounts, "users": []any{map[string]any{"uid": "Ab12", "key": "old"}}, "transport": map[string]any{"max_grant_accounts": 4}})
	if err = db.Update(func(tx *bolt.Tx) error {
		b, e := tx.CreateBucket([]byte("config"))
		if e != nil {
			return e
		}
		return b.Put([]byte("json"), raw)
	}); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	p, a, err := fieldReadPool(path)
	if err != nil || p != "fixture" || len(a) != 15 {
		t.Fatalf("pool read: %v", err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("source DB modified")
	}
	out := filepath.Join(dir, "invitation.json")
	if err = c.ExportAndroid(c.Users[0].ID, out); err != nil {
		t.Fatal(err)
	}
	invitation, _ := os.ReadFile(out)
	var x struct {
		Schema  int `json:"schema_version"`
		Profile struct {
			User     string `json:"user_id"`
			Accounts []any  `json:"accounts"`
		} `json:"profile"`
	}
	if err = json.Unmarshal(invitation, &x); err != nil || x.Schema != 2 || x.Profile.User != c.Users[0].ID || len(x.Profile.Accounts) != 15 {
		t.Fatal("wrong Android invitation format")
	}
}
