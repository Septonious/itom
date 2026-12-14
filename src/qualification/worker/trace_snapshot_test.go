package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestObservedTraceSnapshotRequiresBothSides(t *testing.T) {
	state, out := t.TempDir(), t.TempDir()
	write := func(side, suffix, value string) {
		t.Helper()
		dir := filepath.Join(state, side)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "transport-trace.jsonl"+suffix), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("client/transport", ".1", "client rotation\n")
	write("server", "", "")
	snapshot := func() error { return snapshotTraces(state, out, "candidate", "native-tun") }
	if err := snapshot(); err == nil || !strings.Contains(err.Error(), "missing server") {
		t.Fatal("empty server side accepted", err)
	}
	check := func(name, want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, "candidate-"+name))
		if err != nil || string(data) != want {
			t.Fatalf("%s %q %v", name, data, err)
		}
	}
	check("client-trace.jsonl.1", "client rotation\n")
	write("server", "", "server runtime\n")
	if err := snapshot(); err != nil {
		t.Fatal(err)
	}
	check("server-trace.jsonl", "server runtime\n")
	if err := snapshotTraces(state, out, "candidate", "direct"); err == nil || !strings.Contains(err.Error(), "missing client") {
		t.Fatal("mixed direct and native traces", err)
	}
	if err := snapshotTraces(state, filepath.Join(out, "absent"), "candidate", "native-tun"); err == nil {
		t.Fatal("ignored output failure")
	}
}
