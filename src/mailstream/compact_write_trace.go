package mailstream

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"itom.local/mailstream/v160"
)

// Only bounded metadata is exported. Error strings from the provider may
// contain credentials, mailbox names or addresses.
type CompactWriteFailure struct {
	AtUS             int64  `json:"at_us"`
	MonoUS           int64  `json:"mono_us"`
	Class            string `json:"class"`
	Phase            string `json:"phase"`
	Error            string `json:"error"`
	Outcome          string `json:"outcome"`
	RecoveryError    string `json:"recovery_error,omitempty"`
	Pipe             uint64 `json:"pipe"`
	CloseCause       string `json:"local_close_cause,omitempty"`
	DecoderClosed    bool   `json:"decoder_closed"`
	Replacement      uint64 `json:"replacement,omitempty"`
	Direction        string `json:"direction"`
	Slot             uint8  `json:"slot"`
	Generation       uint64 `json:"generation"`
	FirstRecord      uint64 `json:"first_record"`
	LastRecord       uint64 `json:"last_record"`
	BodyBytes        int    `json:"body_bytes"`
	Reservation      uint64 `json:"reservation,omitempty"`
	KeptReservations int    `json:"kept_reservations"`
	RetryPhase       string `json:"retry_phase,omitempty"`
	RetryReservation uint64 `json:"retry_reservation,omitempty"`
}

type compactWriteTrace struct {
	mu     sync.Mutex
	count  uint64
	recent [8]CompactWriteFailure
}

func (m *compactMailboxTrace) recordWriteFailure(f CompactWriteFailure) {
	t := &m.writes
	t.mu.Lock()
	defer t.mu.Unlock()
	t.recent[t.count%uint64(len(t.recent))] = f
	t.count++
}

func (t *compactWriteTrace) snapshot() ([]CompactWriteFailure, uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := min(t.count, uint64(len(t.recent)))
	var out []CompactWriteFailure
	for i := t.count - n; i < t.count; i++ {
		out = append(out, t.recent[i%uint64(len(t.recent))])
	}
	return out, t.count
}

func newCompactWriteFailure(fl v160.FolderLease, class string, first, last uint64, size int, timing compactAppendTiming, pipe *mailPipe, kept int, err error) CompactWriteFailure {
	now := time.Now()
	f := CompactWriteFailure{AtUS: now.UnixMicro(), MonoUS: now.Sub(compactTraceOrigin).Microseconds(), Class: class, Phase: timing.phase,
		Error: compactWriteError(err), Outcome: "failed", Pipe: timing.pipe, Direction: fl.Folder.Type.String(), Slot: fl.Folder.Slot, Generation: fl.Generation,
		FirstRecord: first, LastRecord: last, BodyBytes: size, Reservation: timing.reservation, KeptReservations: kept}
	if pipe.traceID == timing.pipe {
		if reason := pipe.closeCause.Load(); reason != nil {
			f.CloseCause = *reason
		}
		select {
		case <-pipe.client.Closed():
			f.DecoderClosed = true
		default:
		}
	}
	return f
}

func compactWriteError(err error) string {
	var op *net.OpError
	var status *imap.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, errCompactAppendUnobserved):
		return "unobserved"
	case errors.Is(err, v160.ErrConflict):
		return "identity_conflict"
	case errors.Is(err, v160.ErrState):
		return "ledger_state"
	case errors.Is(err, v160.ErrCapacity):
		return "capacity"
	case errors.As(err, &op) && op.Timeout():
		return "socket_timeout"
	case errors.Is(err, net.ErrClosed):
		return "socket_closed"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "socket_eof"
	case errors.As(err, &op):
		switch op.Op {
		case "read", "write", "dial":
			return "socket_" + op.Op
		}
		return "socket_io"
	case errors.Is(err, ErrClosed):
		return "carrier_closed"
	case errors.As(err, &status) && status.Type == imap.StatusResponseTypeBye:
		return "imap_bye"
	case errors.As(err, &status):
		return "imap_status"
	default:
		return "operation_failed"
	}
}
