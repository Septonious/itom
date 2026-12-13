// Overlay only. Use real TLS, the pinned test IMAP server and both field
// entry paths. Limit phone TLS bytes once per direction on a shared clock.
package field

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"itom.local/engine/carrier/imap"
)

type rate struct {
	mu    sync.Mutex
	bits  int64
	bytes int
}

func (r *rate) charge(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	time.Sleep(time.Duration(int64(time.Second) * 8 * int64(n) / r.bits))
	r.bytes += n
}
func (r *rate) total() int { r.mu.Lock(); defer r.mu.Unlock(); return r.bytes }

type link struct {
	net.Listener
	connections atomic.Int32
	up, down    rate
}
type limited struct {
	net.Conn
	l *link
}

func (l *link) Accept() (net.Conn, error) {
	c, e := l.Listener.Accept()
	if e != nil {
		return nil, e
	}
	// The Linux endpoint completes both logins before providing a code.
	if l.connections.Add(1) <= 2 {
		return c, nil
	}
	return limited{c, l}, nil
}
func (c limited) Read(b []byte) (int, error) {
	n, e := c.Conn.Read(b)
	c.l.up.charge(n)
	return n, e
}
func (c limited) Write(b []byte) (int, error) {
	c.l.down.charge(len(b))
	return c.Conn.Write(b)
}

type noHint struct {
	imapserver.Session
	count *atomic.Int32
}

func (s noHint) Idle(_ *imapserver.UpdateWriter, stop <-chan struct{}) error {
	s.count.Add(1)
	<-stop
	return nil
}

func TestPairedLowRates(t *testing.T) {
	for _, bps := range []int64{2000000, 5000000} {
		for _, silent := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d_silent_%t", bps, silent), func(t *testing.T) {
				phone, peer := config(t), config(t)
				var suppressed atomic.Int32
				cfg, l, _ := trialFixture(t, phone, bps, func(s imapserver.Session) imapserver.Session {
					if silent {
						return noHint{s, &suppressed}
					}
					return s
				})
				ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
				defer cancel()
				ready := make(chan string, 1)
				done := make(chan Report, 1)
				go func() { done <- run(ctx, peer, cfg, "", func(code string) error { ready <- code; return nil }) }()
				var code string
				select {
				case code = <-ready:
				case r := <-done:
					t.Fatal(r.Text())
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				client := run(ctx, phone, cfg, code, nil)
				if client.Status != "complete" {
					cancel()
				}
				server := <-done
				t.Logf("Phone TLS bytes up %d down %d, silent waits %d", l.up.total(), l.down.total(), suppressed.Load())
				if silent && suppressed.Load() == 0 || l.connections.Load() != 4 || client.Trial == "" || client.Trial != server.Trial ||
					l.up.total() <= client.Sent || l.down.total() <= server.Sent {
					t.Error("wrong workload")
				}
				for _, r := range []Report{client, server} {
					t.Log(r.Text())
					if r.Status != "complete" || len(r.Samples) != 20 || r.Consumed != 335000 || r.Unconfirmed != 0 || r.Retained != uint64(r.Sent) {
						t.Error("truncated delivery")
					}
					for _, s := range r.Samples {
						if s.RTT <= 0 {
							t.Error("missing RTT")
						}
					}
				}
			})
		}
	}
}

func trialFixture(t *testing.T, phone Config, bps int64, wrap func(imapserver.Session) imapserver.Session) (imap.TLSConfig, *link, []byte) {
	t.Helper()
	test := httptest.NewTLSServer(nil)
	test.Close()
	roots := x509.NewCertPool()
	roots.AddCert(test.Certificate())
	mem := imapmemserver.New()
	user := imapmemserver.NewUser(phone.User, phone.Password)
	for _, name := range []string{"INBOX", upFolder, downFolder} {
		if err := user.Create(name, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(user)

	srv := imapserver.New(&imapserver.Options{
		Caps: protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}, protocol.CapIdle: {}},
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			s := imapserver.Session(mem.NewSession())
			s = wrap(s)
			return s, nil, nil
		},
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &link{Listener: listener, up: rate{bits: bps}, down: rate{bits: bps}}
	exited := make(chan error, 1)
	go func() {
		exited <- srv.Serve(tls.NewListener(l, &tls.Config{Certificates: test.TLS.Certificates, MinVersion: tls.VersionTLS12}))
	}()
	t.Cleanup(func() { srv.Close(); <-exited })
	cfg := imap.TLSConfig{Address: l.Addr().String(), ServerName: "127.0.0.1", RootCAs: roots, Timeout: timeout, MaxMessageBytes: maxLiteral}
	return cfg, l, test.Certificate().Raw
}
