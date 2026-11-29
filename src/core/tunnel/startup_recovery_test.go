package tunnel

import (
	"context"
	"itom.local/mailstream/v160"
	"path/filepath"
	"testing"
)

func TestRC7StartupRecoveryPreservesUnavailableDebt(t *testing.T) {
	dir := t.TempDir()
	r, err := v160.OpenRegistry(filepath.Join(dir, "registry.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.RegisterUser("abcd"); err != nil {
		t.Fatal(err)
	}
	l, err := r.Begin(v160.Key{User: "abcd", Session: 1})
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.Prepare(l, "missing-account", v160.Folder{Key: l.Key, Type: v160.ControlDown})
	if err != nil {
		t.Fatal(err)
	}
	if err = r.ConfirmCreated(f, 1, 0); err != nil {
		t.Fatal(err)
	}
	if err = r.Fence(l); err != nil {
		t.Fatal(err)
	}
	trace, err := newTrace(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = recoverStartupDebt(context.Background(), r, nil, false, trace); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Proof(f); err != nil {
		t.Fatal("unverified ownership lost", err)
	}
	if _, err = r.Begin(v160.Key{User: "abcd", Session: 2}); err != nil {
		t.Fatal("fresh startup blocked", err)
	}
}
