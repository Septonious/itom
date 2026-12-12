package imap

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/session"
)

func TestMailboxEpochCancellationJoinsOwners(t *testing.T) {
	var count atomic.Int32
	committed, releaseProvider := make(chan struct{}), make(chan struct{})
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &count, func() bool {
			if count.Load() == 1 {
				close(committed)
				<-releaseProvider
			}
			return false
		}}
	})
	defer close(releaseProvider)
	life, e := session.NewLifecycle(context.Background(), []string{"fixture-account"})
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	writerLease, e := life.Acquire(1, "fixture-account", session.DataWriter)
	if e != nil {
		t.Fatal(e)
	}
	readerLease, e := life.Acquire(1, "fixture-account", session.DataReader)
	if e != nil {
		t.Fatal(e)
	}
	defer readerLease.Release()
	defer writerLease.Release()
	writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	writerDone := make(chan error, 1)
	go func() {
		_, e := writer.Append(writerLease.Context(), "fixture-retention", message(1))
		writer.Close()
		writerLease.Release()
		writerDone <- e
	}()
	select {
	case <-committed:
	case <-ctx.Done():
		t.Fatal("fixture did not reach committed operation")
	}
	epochDone := make(chan error, 1)
	go func() {
		epoch, e := life.Advance(ctx, 1)
		if e == nil && epoch != 2 {
			e = errors.New("incorrect epoch")
		}
		epochDone <- e
	}()
	select {
	case <-writerLease.Context().Done():
	case <-ctx.Done():
		t.Fatal("writer not cancelled")
	}
	select {
	case e := <-writerDone:
		if !errors.Is(e, ErrAppendUncertain) || !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("writer did not join")
	}
	if life.Current(readerLease) || life.Current(writerLease) {
		t.Fatal("old role remains current")
	}
	if _, e = life.Acquire(1, "fixture-account", session.DataReader); !errors.Is(e, session.ErrDraining) {
		t.Fatal(e)
	}
	select {
	case e = <-epochDone:
		t.Fatalf("advanced before reader acknowledged: %v", e)
	default:
	}
	reader.Close()
	readerLease.Release()
	select {
	case e = <-epochDone:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("epoch did not advance")
	}
	fresh, e := life.Acquire(2, "fixture-account", session.DataReader)
	if e != nil {
		t.Fatal(e)
	}
	newReader := fixtureOwner(t, cfg)
	obs, e := newReader.Inspect(fresh.Context(), "fixture-retention")
	if e != nil || obs.Messages != 1 {
		t.Fatalf("new owner did not observe committed message: %+v %v", obs, e)
	}
	newReader.Close()
	fresh.Release()
	if e = life.Close(ctx); e != nil {
		t.Fatal(e)
	}
	if life.Status().Owners != 0 {
		t.Fatal("roles leaked")
	}
}
