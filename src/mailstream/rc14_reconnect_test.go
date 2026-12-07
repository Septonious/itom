package mailstream

import (
	"bytes"
	"context"
	imap "github.com/emersion/go-imap/v2"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestRC14AdaptiveTwentyReconnectsPreserveForeignMail(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 4)
	const identity = "rc14-twenty-reconnect"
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
	ids := make([]string, 2)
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
					AdaptiveAccounts: true, AccountCeiling: func(int) {}, Admit: func() (func(), error) { live.Add(1); return func() { live.Add(-1) }, nil }, InitialAccountGrant: func() []string { return ids }, LiveAccountGrant: func() []string { return ids }, Connected: func(s *Session) { connected <- s }, Disconnected: func(s *Session) { retired <- s },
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
					s, e := ConnectAdaptive(attempt, client, identity, key, len(accounts))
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
