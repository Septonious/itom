package tunnel

import (
	"itom.local/mailstream"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTraceTwoSessionsReplaceAndStop(t *testing.T) {
	dir := t.TempDir()
	pair, err := serverTraces(dir, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	a, b := pair[0], pair[1]
	defer a.close()
	defer b.close()
	if a.limit+b.limit > TraceFileBytes {
		t.Fatal("combined trace budget")
	}
	x, y, z := new(mailstream.Session), new(mailstream.Session), new(mailstream.Session)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.changeSession(nil, x, "mailstream-11111111.json"))
	must(b.changeSession(nil, y, "mailstream-22222222.json"))
	must(a.sessionRecord(x, 1, true))
	must(b.sessionRecord(y, 2, true))
	must(a.changeSession(nil, z, "mailstream-11111111.json"))
	must(a.sessionRecord(z, 3, true))
	must(a.sessionRecord(x, 4, true))
	must(a.changeSession(x, nil, ""))
	for path, want := range map[string]string{a.path: "3\n", a.snapshot: "3", b.path: "2\n", b.snapshot: "2"} {
		raw, err := os.ReadFile(path)
		must(err)
		if string(raw) != want {
			t.Fatal(filepath.Base(path), string(raw))
		}
	}
	must(a.changeSession(z, nil, ""))
	must(a.sessionRecord(z, 5, true))
	for _, path := range []string{a.path, a.snapshot, TraceEpochPath(a.path)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("trace remained %s", path)
		}
	}
	_, err = os.Stat(b.path)
	must(err)
}

func TestTraceRetirementInvalidatesTemporaryDownloads(t *testing.T) {
	state := t.TempDir()
	cache := filepath.Join(state, "admin-exports")
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(cache, name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	id := strings.Repeat("a", 32)
	write("12345678-" + id + ".zip")
	write("saved-archive.zip")
	pair, err := serverTraces(filepath.Join(state, "tunnel-server"), 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer pair[0].close()
	defer pair[1].close()
	session := new(mailstream.Session)
	if err = pair[1].changeSession(nil, session, ""); err != nil {
		t.Fatal(err)
	}
	write("12345678-" + id + "-" + id + ".zip")
	if err = pair[1].changeSession(session, nil, ""); err != nil {
		t.Fatal(err)
	}
	items, err := os.ReadDir(cache)
	if err != nil || len(items) != 1 || items[0].Name() != "saved-archive.zip" {
		t.Fatal(items, err)
	}
}
