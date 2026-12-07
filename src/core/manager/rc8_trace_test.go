package manager

import (
	"archive/zip"
	"io"
	"itom.local/core/tunnel"
	"os"
	"path/filepath"
	"testing"
)

func TestRC8ExportIncludesEveryTraceGeneration(t *testing.T) {
	dir := t.TempDir()
	names := tunnel.TraceNames()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(t.TempDir(), "trace.zip")
	if err := writeTraceBundle(dir, archive); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != len(names)+1 {
		t.Fatalf("exported %d files", len(z.File))
	}
	for i, name := range names {
		f := z.File[i+1]
		if f.Name != name {
			t.Fatalf("expected %s got %s", name, f.Name)
		}
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil || string(b) != name+"\n" {
			t.Fatal("wrong export contents", name, e)
		}
	}
}
