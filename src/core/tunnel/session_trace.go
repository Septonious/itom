package tunnel

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"itom.local/mailstream"
)

// There are at most two configured users. Each has a separate writer so
// replacing one authenticated session never removes another user's history.
// All writers together stay within the old seven-file byte budget.
func serverTraces(dir string, users int, off bool) ([2]*traceWriter, error) {
	var writers [2]*traceWriter
	for i, name := range []string{TraceBase, TracePeer} {
		w, err := openTrace(dir, name, TraceFileBytes/int64(max(1, users)))
		if err != nil {
			for _, old := range writers {
				if old != nil {
					_ = old.close()
				}
			}
			return writers, err
		}
		w.disabled = off
		writers[i] = w
	}
	return writers, nil
}

// A runtime tick can race disconnect or replacement. Capture the session
// pointer before sampling and recheck under the same lock as the reset.
func (t *traceWriter) changeSession(old, next *mailstream.Session, snapshot string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || old != nil && t.session != old {
		return nil
	}
	t.session = next
	if snapshot != "" {
		t.snapshot = filepath.Join(filepath.Dir(t.path), snapshot)
	}
	return t.resetLocked(next != nil)
}

func (t *traceWriter) sessionRecord(s *mailstream.Session, row any, latest bool) error {
	if s == nil || t.disabled {
		return nil
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.session != s {
		return nil
	}
	err = t.writeLocked(raw, time.Now())
	if latest && t.snapshot != "" {
		err = errors.Join(err, writePrivate(t.snapshot, row))
	}
	return err
}
