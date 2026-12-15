package manager

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"itom.local/core/servercfg"
	"itom.local/core/tunnel"
)

func (u *UI) followTrace() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("trace viewer requires a Linux server")
	}
	if c, e := servercfg.Load(u.db()); e == nil && c.DiagnosticsMode == "off" {
		fmt.Fprintln(u.Out, "Server tracing is disabled. Enable it in option 14 and restart the service.")
		return nil
	}
	fmt.Fprintln(u.Out, "Latest 30 transport events, then live updates. Ctrl+C returns to the menu.")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	args := []string{"-n", "30", "-F", "--", filepath.Join(u.State, "tunnel-server", tunnel.TraceBase)}
	if c, e := servercfg.Load(u.db()); e == nil && len(c.Users) > 1 {
		args = append(args, filepath.Join(u.State, "tunnel-server", tunnel.TracePeer))
	}
	cmd := exec.CommandContext(ctx, "tail", args...)
	cmd.Stdout = u.Out
	cmd.Stderr = u.Out
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil
	}
	return err
}
func (u *UI) exportTrace() error {
	directory := "/tmp"
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	path := filepath.Join(directory, "ITOM_server_"+time.Now().UTC().Format("20060102T150405.000000000Z")+".zip")
	fmt.Fprintln(u.Out, "Preparing server diagnostics archive…")
	if err := writeTraceBundle(filepath.Join(u.State, "tunnel-server"), path); err != nil {
		return err
	}
	fmt.Fprintln(u.Out, "Diagnostics archive:", path)
	return nil
}
func writeTraceBundle(dir, path string) error {
	return writeTraceBundleWithMirror(dir, path, nil)
}

func writeTraceBundleWithMirror(dir, path string, mirror io.Writer) (err error) {
	type source struct {
		name string
		file *os.File
		size int64
	}
	var sources []source
	defer func() {
		for _, s := range sources {
			s.file.Close()
		}
	}()
	// Keep descriptors open through rotation and copy only the snapshotted length.
	epoch := TraceEpoch(dir)
	if epoch == "" {
		return errTraceChanged
	}
	names := append(tunnel.TraceNames(), tunnel.PeerTraceNames()...)
	current, err := filepath.Glob(filepath.Join(dir, "mailstream-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9].json"))
	if err != nil {
		return err
	}
	// At most two configured users. Bound bundle size even with unexpected files.
	for _, path := range current[:min(2, len(current))] {
		names = append(names, filepath.Base(path))
	}
	for _, name := range names {
		f, e := os.Open(filepath.Join(dir, name))
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		st, e := f.Stat()
		if e != nil {
			f.Close()
			return e
		}
		sources = append(sources, source{name, f, min(st.Size(), tunnel.TraceFileBytes)})
	}
	now := time.Now()
	if TraceEpoch(dir) != epoch {
		return errTraceChanged
	}
	if len(sources) == 0 {
		return fmt.Errorf("no trace available; start the service")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if e := file.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(path)
		}
	}()
	var output io.Writer = file
	if mirror != nil {
		output = io.MultiWriter(file, mirror)
	}
	z := zip.NewWriter(output)
	meta, e := z.Create("capture.json")
	if e != nil {
		return e
	}
	if e = json.NewEncoder(meta).Encode(map[string]any{"schema": 1, "revision": tunnel.TransportRevision, "created_utc": time.Now().UTC(), "live_snapshot_best_effort": true, "trace_files": len(sources), "retention_target_seconds": tunnel.TraceRetentionSeconds, "trace_file_byte_cap": tunnel.TraceFileBytes, "trace_rotations": tunnel.TraceRotations, "go": runtime.Version(), "plaintext_payload": false}); e != nil {
		return e
	}
	for _, s := range sources {
		w, e := z.Create(s.name)
		if e != nil {
			return e
		}
		if e = copyTraceRows(w, io.LimitReader(s.file, s.size), now); e != nil {
			return e
		}
	}
	if TraceEpoch(dir) != epoch {
		return errTraceChanged
	}
	return z.Close()
}

// ExportDiagnostics writes the same bounded trace bundle used by the CLI.
func ExportDiagnostics(state, path string) error {
	return writeTraceBundle(filepath.Join(state, "tunnel-server"), path)
}

// ExportDiagnosticsDigest hashes the exact ZIP bytes as they are written,
// including the directory produced by zip.Close. A failed close has no digest.
func ExportDiagnosticsDigest(state, path string) (string, error) {
	h := sha256.New()
	if err := writeTraceBundleWithMirror(filepath.Join(state, "tunnel-server"), path, h); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
