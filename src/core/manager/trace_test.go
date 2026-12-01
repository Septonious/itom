package manager

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestCompactTraceExport(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"transport-trace.jsonl.2", "transport-trace.jsonl.1", "transport-trace.jsonl", "mailstream-a7K9.json", "mailstream-Z000.json"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("{}\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(dir, "export.zip")
	if err := writeTraceBundle(dir, dest); err != nil {
		t.Fatal(err)
	}
	r, e := zip.OpenReader(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if len(r.File) != 6 {
		t.Fatalf("expected metadata + five trace files, got %d", len(r.File))
	}
}
