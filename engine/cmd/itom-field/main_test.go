package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "account")
	for _, data := range []string{`{"user":"a","password":"b","host":"other"}`, `{"user":"a","password":"b","Password":"other"}`, `{"user":"a"}`, `{}{}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := load(path); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	if err := os.WriteFile(path, []byte(`{"user":"a","password":"b"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := load(path); err != nil || cfg.Password != "b" || cfg.User != "a" {
		t.Fatal("private account rejected")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := load(link); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path); err == nil {
		t.Fatal("public input accepted")
	}
}
