package mailstream

import (
	"bytes"
	"context"
	"errors"
	imap "github.com/emersion/go-imap/v2"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

type rc6MemoryLink struct {
	in, out  chan []byte
	attach   func(context.Context, SessionID) error
	detaches atomic.Int32
}

func (l *rc6MemoryLink) Send(ctx context.Context, b []byte, _ bool) error {
	select {
	case l.out <- bytes.Clone(b):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return ErrCapacity
	}
}
func (l *rc6MemoryLink) Receive() <-chan []byte { return l.in }
func (l *rc6MemoryLink) Attach(ctx context.Context, id SessionID) error {
	if l.attach != nil {
		return l.attach(ctx, id)
	}
	return nil
}
func (l *rc6MemoryLink) Detach(SessionID) { l.detaches.Add(1) }
func (l *rc6MemoryLink) Close() error     { return nil }

func TestRC6AttachTimeoutReleasesAdmission(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, b := make(chan []byte, 128), make(chan []byte, 128)
	client := &rc6MemoryLink{in: a, out: b}
	var attempts, owners atomic.Int32
	server := &rc6MemoryLink{in: b, out: a, attach: func(ctx context.Context, _ SessionID) error {
		if attempts.Add(1) == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}}
	key := bytes.Repeat([]byte{7}, 32)
	failure := make(chan error, 1)
	ready := make(chan *Session, 1)
	ended := make(chan *Session, 1)
	done := make(chan error, 1)
	go func() {
		done <- ServeWithOptions(ctx, server, "rc6-attach-timeout", key, nil, ServerOptions{
			AttachTimeout: 40 * time.Millisecond,
			Admit: func() (func(), error) {
				if owners.Add(1) != 1 {
					owners.Add(-1)
					return nil, ErrBusy
				}
				return func() { owners.Add(-1) }, nil
			},
			HandshakeFailure: func(stage string, err error) {
				if stage == "ATTACH" {
					failure <- err
				}
			},
			Connected: func(s *Session) { ready <- s }, Disconnected: func(s *Session) { ended <- s },
		})
	}()
	first, stop := context.WithTimeout(ctx, 250*time.Millisecond)
	_, err := Connect(first, client, "rc6-attach-timeout", key)
	stop()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("first candidate: %v", err)
	}
	select {
	case e := <-failure:
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("missing attach failure")
	}
	if owners.Load() != 0 || server.detaches.Load() != 1 {
		t.Fatalf("stale admission: owners=%d detaches=%d", owners.Load(), server.detaches.Load())
	}
	session, err := Connect(ctx, client, "rc6-attach-timeout", key)
	if err != nil {
		t.Fatal("fresh candidate", err)
	}
	defer session.Close()
	var peer *Session
	select {
	case peer = <-ready:
	case <-ctx.Done():
		t.Fatal("no connected event")
	}
	if _, err = session.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	peer.Close()
	select {
	case s := <-ended:
		if s != peer || owners.Load() != 0 {
			t.Fatal("retirement not fenced")
		}
	case <-ctx.Done():
		t.Fatal("no retired event")
	}
	cancel()
	<-done
}

// Real TLS IMAP, persistent provider and local retention stores. This is a
// graceful-session regression, not a crash or provider-outage qualification.
func TestRC6DurableTwentyReconnectsPreserveForeignMail(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 15)
	const identity = "rc6-twenty-reconnect"
	const foreign = "itom-protected-legacy-up-session-v2"
	p, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = p.client.Create(foreign, nil).Wait(); err != nil {
		p.close()
		t.Fatal(err)
	}
	cmd, err := p.startAppend(foreign, []byte("Subject: fixture foreign mail\r\n\r\nleave untouched"))
	if err == nil {
		_, err = cmd.Wait()
	}
	p.close()
	if err != nil {
		t.Fatal(err)
	}
	serverDir, clientDir := t.TempDir(), t.TempDir()
	key := bytes.Repeat([]byte{9}, 32)
	ids := make([]string, 8)
	for i := range ids {
		ids[i] = accounts[i].ID
	}
	for epoch := 0; epoch < 2; epoch++ {
		func() {
			server, err := NewStoredIMAPLink(ctx, identity, accounts, false, serverDir)
			if err != nil {
				t.Fatal(err)
			}
			life, stop := context.WithCancel(ctx)
			done := make(chan error, 1)
			connected := make(chan *Session, 1)
			retired := make(chan *Session, 1)
			var live atomic.Int32
			go func() {
				done <- ServeWithOptions(life, server, identity, key, func(context.Context, string, string) (net.Conn, error) {
					a, b := net.Pipe()
					go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
					return a, nil
				}, ServerOptions{
					Admit: func() (func(), error) { live.Add(1); return func() { live.Add(-1) }, nil }, InitialAccountGrant: func() []string { return ids }, LiveAccountGrant: func() []string { return ids }, Connected: func(s *Session) { connected <- s }, Disconnected: func(s *Session) { retired <- s },
				})
			}()
			defer func() {
				stop()
				if e := server.Close(); e != nil {
					t.Error(e)
				}
				select {
				case <-done:
				case <-ctx.Done():
					t.Error(ctx.Err())
				}
			}()
			for i := 0; i < 10; i++ {
				func() {
					client, e := NewStoredIMAPLink(ctx, identity, accounts, true, clientDir)
					if e != nil {
						t.Fatal(e)
					}
					defer client.Close()
					attempt, finish := context.WithTimeout(ctx, 8*time.Second)
					s, e := Connect(attempt, client, identity, key)
					finish()
					if e != nil {
						t.Fatalf("epoch %d round %d connect: %v", epoch, i, e)
					}
					defer s.Close()
					var peer *Session
					select {
					case peer = <-connected:
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
					attempt, finish = context.WithTimeout(ctx, 5*time.Second)
					_, e = s.Ping(attempt)
					finish()
					if e != nil {
						t.Fatalf("epoch %d round %d echo: %v", epoch, i, e)
					}
					if e = s.Close(); e != nil {
						t.Fatal(e)
					}
					if e = client.Close(); e != nil {
						t.Fatal(e)
					}
					peer.Close()
					select {
					case old := <-retired:
						if old != peer || live.Load() != 0 {
							t.Fatal("live admission leaked")
						}
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
					t.Logf("durable epoch=%d round=%d live=%d retained=%d", epoch, i, live.Load(), server.Snapshot().RetainedBytes)
				}()
			}
		}()
	}
	p, err = openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	status, err := p.client.Status(foreign, &imap.StatusOptions{NumMessages: true}).Wait()
	if err != nil || status.NumMessages == nil || *status.NumMessages != 1 {
		t.Fatalf("foreign mail modified: %v %v", status, err)
	}
}
