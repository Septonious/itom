package tunnel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	mailstream "itom.local/mailstream"
)

// Six completed two-minute generations plus the current one give at least
// ten minutes at the normal snapshot cadence. The independent byte cap is
// deliberately hard: unusually dense diagnostics can shorten the time span.
const (
	TraceRotations        = 6
	TraceFileBytes        = 16 << 20
	TraceRetentionSeconds = 600
	traceGenerationAge    = 2 * time.Minute
)

// TraceNames is also used by the server exporter; oldest generation first.
func TraceNames() []string {
	names := make([]string, 0, TraceRotations+1)
	for i := TraceRotations; i > 0; i-- {
		names = append(names, "transport-trace.jsonl."+strconv.Itoa(i))
	}
	return append(names, "transport-trace.jsonl")
}

type traceWriter struct {
	mu       sync.Mutex
	path     string
	disabled bool
	started  time.Time
}

func newTrace(dir string) (*traceWriter, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, errors.New("MAILSTREAM_DIAGNOSTICS")
	}
	return &traceWriter{path: diagnosticPath(dir)}, nil
}
func (t *traceWriter) record(value any) error {
	return t.recordAt(value, time.Now())
}

// Recover the age of an existing generation on process/service restart.
// A malformed old record cannot cause unbounded reading or prevent logging.
func traceStart(path string, fallback time.Time) time.Time {
	f, err := os.Open(path)
	if err != nil {
		return fallback
	}
	defer f.Close()
	line, err := bufio.NewReaderSize(f, (128<<10)+2).ReadSlice('\n')
	if err != nil {
		return fallback
	}
	var first struct {
		SampledAtMS int64
		StartedAtUS int64
	}
	if json.Unmarshal(line, &first) == nil {
		if first.SampledAtMS > 0 {
			return time.UnixMilli(first.SampledAtMS)
		}
		if first.StartedAtUS > 0 {
			return time.UnixMicro(first.StartedAtUS)
		}
	}
	return fallback
}

func (t *traceWriter) recordAt(value any, now time.Time) error {
	if t.disabled {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(raw) > 128<<10 {
		return errors.New("MAILSTREAM_DIAGNOSTIC_LIMIT")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if info, e := os.Stat(t.path); e == nil {
		if t.started.IsZero() {
			t.started = traceStart(t.path, info.ModTime())
		}
		if info.Size() > 0 && (info.Size()+int64(len(raw)+1) > TraceFileBytes || now.Sub(t.started) >= traceGenerationAge) {
			for i := TraceRotations; i > 0; i-- {
				src := t.path
				if i > 1 {
					src += "." + strconv.Itoa(i-1)
				}
				if e := os.Rename(src, t.path+"."+strconv.Itoa(i)); e != nil && !os.IsNotExist(e) {
					return e
				}
			}
			t.started = now
		}
	} else if !os.IsNotExist(e) {
		return e
	} else {
		t.started = now
	}
	if t.started.IsZero() || t.started.After(now) {
		t.started = now
	}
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
