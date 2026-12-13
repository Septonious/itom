package manager

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"itom.local/core/tunnel"
)

// A stale picker or a partially downloaded admin archive must not join
// different sessions. This value never leaves the server.
func TraceEpoch(dir string) string {
	var epochs [2]string
	for i, name := range []string{tunnel.TraceBase, tunnel.TracePeer} {
		f, err := os.Open(tunnel.TraceEpochPath(filepath.Join(dir, name)))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return ""
		}
		token, err := io.ReadAll(io.LimitReader(f, 65))
		f.Close()
		if err != nil || len(token) < 16 || len(token) > 64 {
			return ""
		}
		epochs[i] = string(token)
	}
	if epochs == [2]string{} {
		return ""
	}
	digest := sha256.Sum256([]byte(epochs[0] + "\x00" + epochs[1]))
	return hex.EncodeToString(digest[:16])
}

// One bounded scanner per open descriptor, even when the writer is rotating.
// Ignore partial lines and out-of-window records after a wall clock change.
func copyTraceRows(dst io.Writer, src io.Reader, now time.Time) error {
	scan := bufio.NewScanner(src)
	scan.Buffer(make([]byte, 64<<10), (128<<10)+2)
	cutoff := now.Add(-tunnel.TraceRetentionSeconds * time.Second).UnixMilli()
	for scan.Scan() {
		row := scan.Bytes()
		var stamp struct{ SampledAtMS int64 }
		if json.Unmarshal(row, &stamp) != nil || stamp.SampledAtMS <= cutoff || stamp.SampledAtMS > now.UnixMilli() {
			continue
		}
		if _, err := dst.Write(row); err != nil {
			return err
		}
		if _, err := io.WriteString(dst, "\n"); err != nil {
			return err
		}
	}
	return scan.Err()
}

var errTraceChanged = errors.New("trace session ended or changed")
