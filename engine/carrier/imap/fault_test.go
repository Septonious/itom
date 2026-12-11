package imap

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// A real local IMAP session wrapper hides or delays a successful APPEND's
// completion. It never mutates unrelated mail or accesses an external server.
type appendFault struct {
	imapserver.Session
	count       *atomic.Int32
	afterCommit func() bool
}

func (s appendFault) Append(folder string, r protocol.LiteralReader, o *protocol.AppendOptions) (*protocol.AppendData, error) {
	data, err := s.Session.Append(folder, r, o)
	if err != nil {
		return data, err
	}
	s.count.Add(1)
	if s.afterCommit() {
		return nil, nil
	}
	return data, nil
}
func TestCommittedAppendWithoutUID(t *testing.T) {
	var count atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &count, func() bool { return true }}
	})
	m, err := ConnectTLS(context.Background(), cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ref, err := m.Append(context.Background(), "INBOX", message(11))
	if ref != (Reference{}) || !errors.Is(err, ErrAppendUncertain) || !errors.Is(err, ErrUnverified) {
		t.Fatalf("unexpected result %v %v", ref, err)
	}
	if _, err = m.Append(context.Background(), "INBOX", message(11)); !errors.Is(err, ErrClosed) || errors.Is(err, ErrAppendUncertain) {
		t.Fatalf("retired owner accepted operation: %v", err)
	}
	if count.Load() != 1 {
		t.Fatalf("unexpected append count: %d", count.Load())
	}
}
func TestCommittedAppendInterrupted(t *testing.T) {
	var count atomic.Int32
	committed, release := make(chan struct{}), make(chan struct{})
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &count, func() bool { close(committed); <-release; return false }}
	})
	defer close(release)
	m, err := ConnectTLS(context.Background(), cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := m.Append(ctx, "INBOX", message(12)); done <- e }()
	select {
	case <-committed:
	case <-time.After(time.Second):
		t.Fatal("append not committed")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrAppendUncertain) || !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("append did not cancel")
	}
	if count.Load() != 1 {
		t.Fatal("unexpected duplicate append")
	}
}

// A stalled ordinary mailbox write must not block a separate authenticated
// reader or cause that reader to be cancelled with the failed writer.
func TestStalledAppendDoesNotBlockIndependentReader(t *testing.T) {
	var count atomic.Int32
	committed, release := make(chan struct{}), make(chan struct{})
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &count, func() bool {
			if count.Load() == 2 {
				close(committed)
				<-release
			}
			return false
		}}
	})
	defer close(release)
	ctx := context.Background()
	reader, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	want := message(20)
	ref, err := reader.Append(ctx, "INBOX", want)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	written := make(chan error, 1)
	go func() { _, e := writer.Append(wctx, "INBOX", message(21)); written <- e }()
	select {
	case <-committed:
	case <-time.After(time.Second):
		t.Fatal("writer did not reach fault")
	}
	readCtx, readCancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer readCancel()
	got, err := reader.Read(readCtx, ref)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("independent reader failed: %v", err)
	}
	cancel()
	select {
	case e := <-written:
		if !errors.Is(e, ErrAppendUncertain) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("writer did not cancel")
	}
	got, err = reader.Read(ctx, ref)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("reader retired with writer: %v", err)
	}
}
