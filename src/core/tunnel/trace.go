package tunnel

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	mailstream "itom.local/mailstream"
)

// Rotate independently on age and size. Retire a complete slice when
// its oldest record reaches the five-minute boundary. Dense traces can
// cover less time. No compaction or scanning on the traffic path.
const (
	TraceRotations        = 6
	TraceFileBytes        = 16 << 20
	TraceRetentionSeconds = 300
	traceLifetime         = TraceRetentionSeconds * time.Second
	traceGenerationAge    = traceLifetime / TraceRotations
	TraceBase             = "transport-trace.jsonl"
	TracePeer             = "peer-transport-trace.jsonl"
)

func TraceEpochPath(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".epoch")
}
func TraceNames() []string     { return traceNames(TraceBase) }
func PeerTraceNames() []string { return traceNames(TracePeer) }

func traceNames(path string) []string {
	names := make([]string, 0, TraceRotations+1)
	for i := TraceRotations; i > 0; i-- {
		names = append(names, path+"."+strconv.Itoa(i))
	}
	return append(names, path)
}

// Serialise ownership changes, never writes across unrelated profiles.
// A late Close or timer from the previous generation cannot touch a successor.
var traceOwners = make(map[string]*traceWriter)
var traceTransition sync.Mutex

type traceWriter struct {
	mu       sync.Mutex
	path     string
	disabled bool
	closed   bool
	limit    int64
	started  time.Time
	ages     [TraceRotations + 1]time.Time
	timer    *time.Timer
	cacheDir string
	snapshot string
	session  *mailstream.Session
}

func newTrace(dir string) (*traceWriter, error) { return openTrace(dir, TraceBase, TraceFileBytes) }

func openTrace(dir, name string, limit int64) (*traceWriter, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, errors.New("MAILSTREAM_DIAGNOSTICS")
	}
	traceTransition.Lock()
	defer traceTransition.Unlock()
	t := &traceWriter{path: filepath.Join(dir, name), limit: limit}
	t.mu.Lock()
	defer t.mu.Unlock()
	if prior := traceOwners[t.path]; prior != nil {
		prior.mu.Lock()
		prior.closed = true
		if prior.timer != nil {
			prior.timer.Stop()
		}
		prior.mu.Unlock()
	}
	traceOwners[t.path] = t
	if err := t.resetLocked(true); err != nil {
		t.closed = true
		delete(traceOwners, t.path)
		return nil, err
	}
	return t, nil
}

func removeTraceFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (t *traceWriter) resetLocked(start bool) error {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.started = time.Time{}
	t.ages = [TraceRotations + 1]time.Time{}
	err := removeTraceFile(TraceEpochPath(t.path))
	if t.cacheDir != "" {
		err = errors.Join(err, clearAdminTraceCache(t.cacheDir))
	}
	names := traceNames(t.path)
	if filepath.Base(t.path) == TraceBase {
		names = append(names, traceNames(filepath.Join(filepath.Dir(t.path), "startup-trace.jsonl"))...)
	}
	if t.snapshot != "" {
		names = append(names, t.snapshot)
	}
	for _, name := range names {
		err = errors.Join(err, removeTraceFile(name))
	}
	if start && err == nil && !t.disabled {
		// The marker is local export metadata, never a transport or user ID.
		err = os.WriteFile(TraceEpochPath(t.path), []byte(rand.Text()), 0600)
	}
	return err
}

func (t *traceWriter) close() error {
	traceTransition.Lock()
	defer traceTransition.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	delete(traceOwners, t.path)
	return t.resetLocked(false)
}

func (t *traceWriter) record(value any) error { return t.recordAt(value, time.Now()) }

func (t *traceWriter) recordAt(value any, now time.Time) error {
	if t.disabled {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.writeLocked(raw, now)
}

func (t *traceWriter) expireLocked(now time.Time) error {
	for i := TraceRotations; i >= 0; i-- {
		start := t.ages[i]
		if start.IsZero() {
			continue
		}
		if now.Sub(start) < traceLifetime && !now.Before(start) {
			break
		}
		path := t.path
		if i != 0 {
			path += "." + strconv.Itoa(i)
		} else {
			t.started = time.Time{}
		}
		if err := removeTraceFile(path); err != nil {
			return err
		}
		t.ages[i] = time.Time{}
	}
	return nil
}

func (t *traceWriter) scheduleLocked(now time.Time) {
	if t.timer != nil {
		return
	}
	for i := TraceRotations; i >= 0; i-- {
		if t.ages[i].IsZero() {
			continue
		}
		d := max(time.Second, t.ages[i].Add(traceLifetime).Sub(now))
		var token *time.Timer
		token = time.AfterFunc(d, func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.closed || t.timer != token {
				return
			}
			t.timer = nil
			now := time.Now()
			_ = t.expireLocked(now)
			t.scheduleLocked(now)
		})
		t.timer = token
		return
	}
}

func (t *traceWriter) writeLocked(raw []byte, now time.Time) error {
	if t.closed || t.disabled {
		return nil
	}
	if len(raw) > 128<<10 {
		return errors.New("MAILSTREAM_DIAGNOSTIC_LIMIT")
	}
	if err := t.expireLocked(now); err != nil {
		return err
	}
	if info, e := os.Stat(t.path); e == nil {
		if info.Size() > 0 && (info.Size()+int64(len(raw)+1) > t.limit || now.Sub(t.started) >= traceGenerationAge) {
			for i := TraceRotations; i > 0; i-- {
				src := t.path
				if i > 1 {
					src += "." + strconv.Itoa(i-1)
				}
				if e := os.Rename(src, t.path+"."+strconv.Itoa(i)); e != nil && !os.IsNotExist(e) {
					return e
				}
				t.ages[i] = t.ages[i-1]
			}
			t.started = now
		}
	} else if !os.IsNotExist(e) {
		return e
	} else {
		t.started = now
	}
	t.ages[0] = t.started
	t.scheduleLocked(now)
	f, err := os.OpenFile(t.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(raw, '\n'))
	return errors.Join(err, f.Close())
}
func failureCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "CANCELED"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return "TIMEOUT"
	case errors.Is(err, mailstream.ErrAuth):
		return "AUTHENTICATION"
	case errors.Is(err, mailstream.ErrCapacity):
		return "CAPACITY"
	case errors.Is(err, mailstream.ErrBusy):
		return "SERVER_BUSY"
	case errors.Is(err, mailstream.ErrStorage):
		return "STORAGE_IO"
	case errors.Is(err, mailstream.ErrProtocol):
		return "PROTOCOL"
	case errors.Is(err, mailstream.ErrClosed):
		return "CARRIER_CLOSED"
	default:
		return "UNAVAILABLE"
	}
}
func (t *traceWriter) event(kind string) {
	_ = t.record(map[string]any{"Event": kind, "Revision": TransportRevision, "SampledAtMS": time.Now().UnixMilli()})
}
