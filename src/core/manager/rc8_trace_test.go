package manager

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"itom.local/core/tunnel"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRC8ExportIncludesEveryTraceGeneration(t *testing.T) {
	dir := t.TempDir()
	names := append(tunnel.TraceNames(), tunnel.PeerTraceNames()...)
	for _, base := range []string{tunnel.TraceBase, tunnel.TracePeer} {
		if err := os.WriteFile(tunnel.TraceEpochPath(filepath.Join(dir, base)), []byte("1234567890123456"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UnixMilli()
	row := func(name string) string { return fmt.Sprintf("{\"SampledAtMS\":%d,\"Event\":%q}\n", now, name) }
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(row(name)), 0600); err != nil {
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
		if e != nil || string(b) != row(name) {
			t.Fatal("wrong export contents", name, e)
		}
	}
}

func TestTraceExportExactCutoff(t *testing.T) {
	var input, output bytes.Buffer
	now := time.UnixMilli(800000)
	for _, stamp := range []int{499999, 500000, 500001, 800000, 800001} {
		fmt.Fprintf(&input, "{\"SampledAtMS\":%d}\n", stamp)
	}
	input.WriteString("{\"SampledAt")
	if err := copyTraceRows(&output, &input, now); err != nil {
		t.Fatal(err)
	}
	if output.String() != "{\"SampledAtMS\":500001}\n{\"SampledAtMS\":800000}\n" {
		t.Fatal(output.String())
	}
}
