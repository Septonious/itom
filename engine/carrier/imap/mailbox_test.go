package imap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// The fixture is isolated, loopback-only, with ephemeral credentials and no
// external service. It exercises real IMAP command parsing, not a mock API.
func fixture(t *testing.T, max int64) *Mailbox {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("test-user", "test-password")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		select {
		case <-exited:
		case <-time.After(time.Second):
			t.Error("server failed to stop")
		}
	})
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := imapclient.New(conn, nil)
	if err = client.Login("test-user", "test-password").Wait(); err != nil {
		t.Fatal(err)
	}
	m, err := New(conn, client, max, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = m.Close()
		select {
		case <-client.Closed():
		case <-time.After(time.Second):
			t.Error("decoder failed to stop")
		}
	})
	return m
}
func message(i int) []byte {
	return []byte(fmt.Sprintf("From: fixture@example.test\r\nTo: fixture@example.test\r\nSubject: Qualification %d\r\n\r\nMessage %d\r\n", i, i))
}
func TestMailboxVerifiedRoundTrip(t *testing.T) {
	m := fixture(t, 4096)
	ctx := context.Background()
	data := message(1)
	ref, err := m.Append(ctx, "INBOX", data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Read(ctx, ref)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read mismatch: %q, %v", got, err)
	}
	got, err = m.Read(ctx, ref)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("repeat read: %v", err)
	}
}
func TestMailboxWrongGeneration(t *testing.T) {
	m := fixture(t, 4096)
	ctx := context.Background()
	ref, e := m.Append(ctx, "INBOX", message(2))
	if e != nil {
		t.Fatal(e)
	}
	ref.Validity++
	if _, e = m.Read(ctx, ref); !errors.Is(e, ErrUnverified) {
		t.Fatalf("got %v", e)
	}
	if _, e = m.Append(ctx, "INBOX", message(3)); !errors.Is(e, ErrClosed) {
		t.Fatalf("retired connection reused: %v", e)
	}
}
func TestMailboxSizeAndCancellation(t *testing.T) {
	m := fixture(t, 512)
	if _, e := m.Append(context.Background(), "INBOX", make([]byte, 513)); !errors.Is(e, ErrSize) {
		t.Fatalf("got %v", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := m.Append(ctx, "INBOX", message(1)); !errors.Is(e, context.Canceled) {
		t.Fatalf("got %v", e)
	}
	if _, e := m.Append(context.Background(), "INBOX", message(2)); e != nil {
		t.Fatal(e)
	}
}
func TestMailboxConcurrentOwnership(t *testing.T) {
	m := fixture(t, 4096)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			want := message(i)
			ref, e := m.Append(ctx, "INBOX", want)
			if e != nil {
				t.Error(e)
				return
			}
			got, e := m.Read(ctx, ref)
			if e != nil || !bytes.Equal(got, want) {
				t.Errorf("message %d mismatch: %v", i, e)
			}
		}(i)
	}
	wg.Wait()
}
func TestBlockedOperationRetired(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	m := &Mailbox{conn: a, token: make(chan struct{}, 1), done: make(chan struct{}), timeout: 100 * time.Millisecond}
	defer m.Close()
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- m.operate(ctx, func() error { close(started); var buf [1]byte; _, e := a.Read(buf[:]); return e })
	}()
	<-started
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked cancellation")
	}
	if e := m.operate(context.Background(), func() error { return nil }); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
}

func TestMailboxMissingUID(t *testing.T) {
	m := fixture(t, 4096)
	ctx := context.Background()
	ref, e := m.Append(ctx, "INBOX", message(1))
	if e != nil {
		t.Fatal(e)
	}
	ref.UID += 10
	if got, e := m.Read(ctx, ref); got != nil || !errors.Is(e, ErrUnverified) {
		t.Fatalf("got %q %v", got, e)
	}
}
func TestMailboxOversizedRead(t *testing.T) {
	m := fixture(t, 4096)
	ctx := context.Background()
	want := append(message(2), bytes.Repeat([]byte("x"), 1024)...)
	ref, e := m.Append(ctx, "INBOX", want)
	if e != nil {
		t.Fatal(e)
	}
	// Change the bound only when no operation is active, to exercise a message
	// that was originally accepted under a larger limit.
	m.max = 512
	if got, e := m.Read(ctx, ref); got != nil || !errors.Is(e, ErrSize) {
		t.Fatalf("got %d bytes, %v", len(got), e)
	}
}
func TestMailboxQueuedCancellationDoesNotRetireOwner(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	m := &Mailbox{conn: a, token: make(chan struct{}, 1), done: make(chan struct{}), timeout: time.Second}
	defer m.Close()
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- m.operate(context.Background(), func() error { close(started); <-release; return nil })
	}()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if e := m.operate(ctx, func() error { t.Error("cancelled operation started"); return nil }); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	close(release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if e := m.operate(context.Background(), func() error { return nil }); e != nil {
		t.Fatal(e)
	}
}
