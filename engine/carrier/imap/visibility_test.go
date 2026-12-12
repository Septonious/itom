package imap

import (
	"bytes"
	"context"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// The server exposes an exact fixture-only commit observation before returning
// the command response. This test distinguishes successful storage from a
// successful APPEND reply; it is not a provider visibility guarantee.
type visibilityFixture struct {
	imapserver.Session
	committed chan<- *protocol.AppendData
	release   <-chan struct{}
}

func (s visibilityFixture) Append(folder string, r protocol.LiteralReader, o *protocol.AppendOptions) (*protocol.AppendData, error) {
	d, e := s.Session.Append(folder, r, o)
	if e == nil {
		s.committed <- d
		<-s.release
	}
	return d, e
}

func TestFixtureStorageVisibleBeforeAppendReply(t *testing.T) {
	committed := make(chan *protocol.AppendData, 1)
	release := make(chan struct{})
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return visibilityFixture{s, committed, release} })
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	cfg.MaxMessageBytes = 128 << 10
	cfg.Timeout = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	writer, e := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if e != nil {
		t.Fatal(e)
	}
	defer writer.Close()
	reader, e := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	body := bytes.Repeat(append(bytes.Repeat([]byte("v"), 62), '\r', '\n'), 1024)
	msg := sizeExperimentMessage(body, 1)
	type result struct {
		ref Reference
		err error
	}
	done := make(chan result, 1)
	go func() { ref, e := writer.Append(ctx, "INBOX", msg); done <- result{ref, e} }()
	var ref Reference
	select {
	case d := <-committed:
		if d == nil || d.UID == 0 || d.UIDValidity == 0 {
			t.Fatal("fixture did not observe a verified commit")
		}
		ref = Reference{"INBOX", d.UIDValidity, d.UID}
	case <-ctx.Done():
		t.Fatal("fixture commit missing")
	}
	got, e := reader.Read(ctx, ref)
	if e != nil || !bytes.Equal(got, msg) {
		t.Fatalf("independent reader did not verify stored message: %v", e)
	}
	select {
	case x := <-done:
		t.Fatalf("APPEND reply was not withheld: %+v", x)
	default:
	}
	close(release)
	released = true
	select {
	case x := <-done:
		if x.err != nil || x.ref != ref {
			t.Fatalf("APPEND completion mismatch: %+v", x)
		}
	case <-ctx.Done():
		t.Fatal("completion missing")
	}
}
