package imap

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"

	"itom.local/engine/session"
)

type pairEvent struct {
	dir            estimate.Direction
	path, index    int
	ref            Reference
	body           []byte
	started, ended time.Time
	read           bool
	err            error
}

// Upload and download each use a sender's data writer and the other
// endpoint's data reader. A socket remains leased through the worker join.
type pairEndpoints [2]*session.Lifecycle

func newPairEndpoints(t *testing.T, ctx context.Context, accounts int) pairEndpoints {
	t.Helper()
	var ends pairEndpoints
	names := make([]string, accounts)
	for i := range names {
		names[i] = fmt.Sprint(i)
	}
	for i := range ends {
		s, err := session.NewLifecycle(ctx, names)
		if err != nil {
			t.Fatal(err)
		}
		ends[i] = s
		t.Cleanup(func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := s.Close(closeCtx); err != nil || s.Status().Owners != 0 {
				t.Error("leaked mailbox lease", err)
			}
		})
	}
	return ends
}

func leasedMailbox(t *testing.T, s *session.Lifecycle, p int, role session.Role, cfg TLSConfig) (*Mailbox, context.Context) {
	t.Helper()
	lease, err := s.Acquire(1, fmt.Sprint(p), role)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lease.Release)
	m, err := ConnectTLS(lease.Context(), cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m, lease.Context()
}

type pairWorker struct {
	writerCtx, readerCtx context.Context
	fixturePair
	jobs         chan int
	wake         chan struct{}
	accepted     chan struct{}
	handle       *conductor.Writer
	silent       bool
	reads, empty int
}

// The first writer stays occupied through verified delivery. A second grant
// preferring this writer must use a different live owner or wait. A bounded
// coalescing latch is deliberately disabled in the missing notification case.
type pairStore struct {
	imapserver.Session
	wake    chan struct{}
	barrier <-chan struct{}
	ctx     context.Context
}

func (s pairStore) Append(name string, r protocol.LiteralReader, o *protocol.AppendOptions) (*protocol.AppendData, error) {
	data, err := s.Session.Append(name, r, o)
	if err != nil {
		return nil, err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	if s.barrier != nil {
		select {
		case <-s.barrier:
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		}
	}
	return data, nil
}

func (ends pairEndpoints) worker(t *testing.T, ctx context.Context, f *conductor.Flight, d estimate.Direction, p int, barrier <-chan struct{}, silent bool) *pairWorker {
	t.Helper()
	w := &pairWorker{silent: silent, jobs: make(chan int, 1), wake: make(chan struct{}, 1), accepted: make(chan struct{}, 1)}
	signal := w.wake
	if silent {
		signal = nil
	}
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return pairStore{s, signal, barrier, ctx} })
	cfg.Timeout = 5 * time.Second
	cfg.MaxMessageBytes = 128 << 10
	w.writer, w.writerCtx = leasedMailbox(t, ends[d], p, session.DataWriter, cfg)
	w.reader, w.readerCtx = leasedMailbox(t, ends[1-d], p, session.DataReader, cfg)
	w.slot = fixtureSlot(t, w.reader)
	if d == estimate.Download {
		w.slot.Direction = "down"
	}
	inventory, err := w.writer.Inspect(w.writerCtx, w.slot.Folder)
	if err != nil || inventory.Validity != w.slot.Validity || inventory.Messages != 0 {
		t.Fatal("writer inventory", err)
	}
	w.ledger, err = retention.New(fmt.Sprintf("fixture-%d-%d", d, p), retention.Limits{Bytes: 8 << 20, Slots: 1, Records: retention.GenerationMessages}, func(retention.Snapshot) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = w.ledger.Open(w.slot); err != nil {
		t.Fatal(err)
	}
	w.handle, err = f.BindWriter(1, d, p, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.handle.SetReady(true, 0); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *pairWorker) run(ctx context.Context, wg *sync.WaitGroup, events chan<- pairEvent, d estimate.Direction, p int, corpus map[[32]byte]int) {
	emit := func(e pairEvent) bool {
		select {
		case events <- e:
			return e.err == nil
		case <-ctx.Done():
			return false
		}
	}
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case i := <-w.jobs:
				text := pairText(d, i)
				e := pairEvent{dir: d, path: p, index: i, started: time.Now()}
				e.ref, e.err = w.writer.Append(w.writerCtx, w.slot.Folder, text)
				e.ended = time.Now()
				if !emit(e) {
					return
				}
			}
		}
	})
	wg.Go(func() {
		cursor := Reference{w.slot.Folder, w.slot.Validity, 0}
		// An explicit rescue timer in this fixture simulates a lost tail hint.
		// No production scheduling or additional estimator traffic is implied.
		var fallback <-chan time.Time
		if w.silent {
			rescue := time.NewTicker(60 * time.Millisecond)
			defer rescue.Stop()
			fallback = rescue.C
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-w.wake:
			case <-fallback:
			}
			for {
				e := pairEvent{dir: d, path: p, read: true, started: time.Now()}
				w.reads++
				e.ref, e.body, e.err = w.reader.ReadNext(w.readerCtx, cursor)
				if errors.Is(e.err, ErrNoMessage) {
					w.empty++
					break
				}
				if e.err == nil {
					var ok bool
					e.index, ok = corpus[sha256.Sum256(e.body)]
					if !ok || !bytes.Equal(e.body, pairText(d, e.index)) {
						e.err = ErrUnverified
					}
				}
				e.ended = time.Now()
				if !emit(e) {
					return
				}
				select {
				case <-w.accepted:
					cursor = e.ref
				case <-ctx.Done():
					return
				}
			}
		}
	})
}
