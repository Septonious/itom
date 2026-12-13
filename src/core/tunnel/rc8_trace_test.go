package tunnel

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTraceBoundedToCurrentSessionAndFiveMinutes(t *testing.T) {
	dir := t.TempDir()
	w, err := newTrace(dir)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Unix(1_800_000_000, 0)
	// Same two-second cadence as real runtime; >10 minutes of snapshots,
	// a writer restart halfway through a generation, and continuous rotation.
	for i := 0; i <= 600; i++ {
		now := start.Add(time.Duration(i) * 2 * time.Second)
		if i == 271 {
			old := w
			w, err = newTrace(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer w.close()
			old.event("late")
			if err := old.close(); err != nil {
				t.Fatal(err)
			}
			for _, name := range TraceNames() {
				if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Fatal("trace survived replacement", name)
				}
			}
		}
		if err := w.recordAt(map[string]any{"SampledAtMS": now.UnixMilli(), "i": i}, now); err != nil {
			t.Fatal(err)
		}
	}
	last := -1
	first := -1
	for _, name := range TraceNames() {
		f, err := os.Open(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			var r struct{ I int }
			if err := json.Unmarshal(scan.Bytes(), &r); err != nil {
				t.Fatal(err)
			}
			if first < 0 {
				first = r.I
			} else if r.I != last+1 {
				t.Fatalf("lost or duplicated sample %d -> %d", last, r.I)
			}
			last = r.I
		}
		if err := scan.Err(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if span := (last - first) * 2; last != 600 || span >= 300 || span < 248 {
		t.Fatalf("retained %d seconds", (last-first)*2)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > TraceRotations+2 {
		t.Fatalf("generation count %d %v", len(entries), err)
	}
}

func TestRC8TraceFileByteCeiling(t *testing.T) {
	w, err := newTrace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	// Pre-fill with a sparse file to exercise the exact size boundary without
	// performing hundreds of MiB of test writes.
	f, err := os.Create(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(TraceFileBytes - 2); err != nil {
		t.Fatal(err)
	}
	f.Close()
	now := time.Now()
	w.started = now
	if err = w.recordAt(map[string]string{"fixture": strings.Repeat("x", 1024)}, now); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{w.path, w.path + ".1"} {
		info, e := os.Stat(path)
		if e != nil || info.Size() > TraceFileBytes {
			t.Fatalf("byte cap %s %v", path, e)
		}
	}
}

func TestTraceLongIdleAndLegacyCleanup(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"startup-trace.jsonl", "startup-trace.jsonl.6", "transport-trace.jsonl.4", "ledger"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	w, err := newTrace(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, d := range []int{0, 55, 480} {
		if err := w.recordAt(map[string]int{"sec": d}, now.Add(time.Duration(d)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(w.path)
	if err != nil || string(raw) != "{\"sec\":480}\n" {
		t.Fatal(string(raw), err)
	}
	if err = w.close(); err != nil {
		t.Fatal(err)
	}
	w.event("after close")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "ledger" {
		t.Fatalf("cleanup touched ledger or leaked a trace %v %v", entries, err)
	}
}
