package mailstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

// A provider can temporarily reject overlapping logins to the same account.
// Different accounts are independent; all actual connections use TLS+LOGIN.
type rc10LoginFixture struct {
	mu       sync.Mutex
	active   map[string]bool
	rejected atomic.Int32
	created  atomic.Int32
}
type rc10StartupSession struct {
	imapserver.Session
	f *rc10LoginFixture
}

func (s rc10StartupSession) Login(u, p string) error {
	s.f.mu.Lock()
	if s.f.active[u] {
		s.f.mu.Unlock()
		s.f.rejected.Add(1)
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "temporary account login busy"}
	}
	s.f.active[u] = true
	s.f.mu.Unlock()
	defer func() { s.f.mu.Lock(); delete(s.f.active, u); s.f.mu.Unlock() }()
	time.Sleep(12 * time.Millisecond)
	return s.Session.Login(u, p)
}
func (s rc10StartupSession) Create(n string, o *imap.CreateOptions) error {
	if _, e := v160.ParseFolder(n); e == nil {
		s.f.created.Add(1)
	}
	return s.Session.Create(n, o)
}
func (s rc10StartupSession) missing(n string) error {
	if _, e := v160.ParseFolder(n); e != nil {
		return nil
	}
	if _, e := s.Session.Status(n, &imap.StatusOptions{}); e != nil {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Mailbox doesn't exist: " + n + " (0.002 + 0.000 + 0.001 secs)."}
	}
	return nil
}
func (s rc10StartupSession) Select(n string, o *imap.SelectOptions) (*imap.SelectData, error) {
	if e := s.missing(n); e != nil {
		return nil, e
	}
	return s.Session.Select(n, o)
}
func (s rc10StartupSession) Status(n string, o *imap.StatusOptions) (*imap.StatusData, error) {
	if e := s.missing(n); e != nil {
		return nil, e
	}
	return s.Session.Status(n, o)
}
func (s rc10StartupSession) List(w *imapserver.ListWriter, ref string, p []string, o *imap.ListOptions) error {
	if len(p) == 1 {
		if e := s.missing(p[0]); e != nil {
			return e
		}
	}
	return s.Session.List(w, ref, p, o)
}

type rc10FailFirstDial struct {
	tries atomic.Int32
	base  net.Dialer
}

func (d *rc10FailFirstDial) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if d.tries.Add(1) == 1 {
		return nil, errors.New("fixture transient socket failure")
	}
	return d.base.DialContext(ctx, network, address)
}
func TestRC10CompactFullStartup15Accounts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	f := &rc10LoginFixture{active: map[string]bool{}}
	accounts, _ := applicationMailServerAccounts(t, true, false, func(s imapserver.Session) imapserver.Session { return rc10StartupSession{s, f} }, nil, 15)
	serverReg := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	clientReg := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
	discovery, e := OpenCompactDiscovery(ctx, serverReg, accounts, 4)
	compactMust(t, e)
	defer discovery.Close()
	psk := bytes.Repeat([]byte{0x71}, 32)
	ready := make(chan *CompactConnection, 1)
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- ServeCompactEndpoint(ctx, serverReg, "a7K9", psk, accounts, func(ctx context.Context, _, _ string) (net.Conn, error) {
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				stop := context.AfterFunc(ctx, func() { b.Close() })
				defer stop()
				_, _ = io.Copy(b, b)
			}()
			return a, nil
		}, CompactEndpointOptions{Discovery: discovery, Admit: func(k v160.Key, boot string) ([]string, func(), error) {
			grant := make([]string, 8)
			for i := range grant {
				grant[i] = accounts[i].ID
			}
			return grant, func() {}, nil
		}, ConnectedConnection: func(c *CompactConnection) { ready <- c }, StartupFailure: func(_ v160.Key, stage string, e error) { t.Logf("server startup failure %s: %v", stage, e) }})
	}()
	defer func() { cancel(); <-serverDone }()
	clientAccounts := append([]MailAccount(nil), accounts...)
	fault := &rc10FailFirstDial{}
	clientAccounts[1].Dialer = fault
	var stages []string
	start := time.Now()
	c, e := ConnectCompactEndpoint(ctx, ctx, clientReg, "a7K9", psk, clientAccounts, func(s string) { stages = append(stages, s) })
	compactMust(t, e)
	defer c.Close()
	var peer *CompactConnection
	select {
	case peer = <-ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	t.Logf("attach_ms=%d login_rejects=%d role_dial_attempts=%d stages=%v", time.Since(start).Milliseconds(), f.rejected.Load(), fault.tries.Load(), stages)
	if !bytes.Equal([]byte(stages[0]), []byte("IMAP")) || len(stages) != 3 || stages[1] != "NOISE" || stages[2] != "ROSTER" {
		t.Fatal(stages)
	}
	if fault.tries.Load() < 5 {
		t.Fatal("failed dial not recovered")
	}
	// No pre-creation of unused slots; idle session needs just HELLO/ACK folders.
	time.Sleep(50 * time.Millisecond)
	if n := f.created.Load(); n != 2 {
		t.Fatalf("eager folder creation before application demand: %d", n)
	}
	data := bytes.Repeat([]byte{0x42}, 16<<10)
	conn, e := c.Session.OpenTCP(ctx, "example.invalid:443")
	compactMust(t, e)
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, e = conn.Write(data)
	compactMust(t, e)
	got := make([]byte, len(data))
	_, e = io.ReadFull(conn, got)
	compactMust(t, e)
	if !bytes.Equal(got, data) {
		t.Fatal("echo mismatch")
	}
	conn.Close()
	_, e = c.Session.Ping(ctx)
	compactMust(t, e)
	t.Logf("verified_path_ms=%d", time.Since(start).Milliseconds())
	c.Session.Close()
	if !c.FinalTraceReady() || c.TraceSnapshot() == nil {
		t.Fatal("no final worker snapshot")
	}
	if peer.Session.Err() != nil {
		t.Logf("peer ended: %v", peer.Session.Err())
	}
}
