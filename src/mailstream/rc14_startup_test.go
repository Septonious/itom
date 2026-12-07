package mailstream

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
)

type rc14SlowRoleLogin struct {
	imapserver.Session
	armed   *atomic.Bool
	release <-chan struct{}
	blocked *atomic.Int32
	slow    func(string) bool
}

func (s *rc14SlowRoleLogin) Login(user, password string) error {
	if s.armed.Load() && s.slow(user) {
		s.blocked.Add(1)
		select {
		case <-s.release:
		case <-time.After(14 * time.Second):
		}
	}
	return s.Session.Login(user, password)
}

func TestRC14TwoHealthyLanesWithSlowRoleLogins(t *testing.T) {
	var armed atomic.Bool
	var blocked atomic.Int32
	release := make(chan struct{})
	accounts, _ := applicationMailServerAccounts(t, true, false, func(s imapserver.Session) imapserver.Session {
		return &rc14SlowRoleLogin{s, &armed, release, &blocked, func(u string) bool { return u != "fixture0" && u != "fixture1" }}
	}, nil, 8)
	// The test releases provider-stalled connections before joining its owners.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server, err := NewIMAPLink(ctx, "rc14slow", accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewIMAPLink(ctx, "rc14slow", accounts, true)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	defer func() { close(release); client.Close(); server.Close() }()
	for client.Snapshot().Ready != 8 || server.Snapshot().Ready != 8 {
		select {
		case <-ctx.Done():
			t.Fatal("control bootstrap", ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	armed.Store(true)
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	key := bytes.Repeat([]byte{7}, 32)
	go ServeWithOptions(ctx, server, "rc14slow", key, func(context.Context, string, string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
		return a, nil
	}, ServerOptions{AdaptiveAccounts: true, AccountCeiling: func(int) {}, InitialAccountGrant: func() []string { return ids }, AttachTimeout: 20 * time.Second})
	start := time.Now()
	boot, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	s, err := ConnectAdaptive(boot, client, "rc14slow", key, 8)
	if err != nil {
		t.Fatalf("two healthy lanes blocked by slow roles after %s (%d blocked): %v", time.Since(start), blocked.Load(), err)
	}
	defer s.Close()
	if client.verifiedReadyCount(s.cipher.id) < 2 {
		t.Fatal("false client ready")
	}
	for server.verifiedReadyCount(s.cipher.id) < 2 {
		select {
		case <-boot.Done():
			t.Fatal("server did not confirm both paths")
		case <-time.After(5 * time.Millisecond):
		}
	}
	conn, err := s.OpenTCP(boot, "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second * 2))
	want := bytes.Repeat([]byte{0x42}, 16<<10)
	sent := make(chan error, 1)
	go func() { _, e := conn.Write(want); sent <- e }()
	got := make([]byte, len(want))
	if _, e := io.ReadFull(conn, got); e != nil || !bytes.Equal(got, want) {
		t.Fatalf("integrity: %v", e)
	}
	if e := <-sent; e != nil {
		t.Fatal(e)
	}
	t.Logf("verified two lanes and integrity in %s, %d slow role logins", time.Since(start), blocked.Load())
}

func TestRC14NoFalseReadyWithOneLane(t *testing.T) {
	var armed atomic.Bool
	var blocked, dials atomic.Int32
	release := make(chan struct{})
	accounts, _ := applicationMailServerAccounts(t, true, false, func(s imapserver.Session) imapserver.Session {
		return &rc14SlowRoleLogin{s, &armed, release, &blocked, func(u string) bool { return u != "fixture0" }}
	}, nil, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	server, e := NewIMAPLink(ctx, "rc14floor", accounts, false)
	if e != nil {
		t.Fatal(e)
	}
	client, e := NewIMAPLink(ctx, "rc14floor", accounts, true)
	if e != nil {
		server.Close()
		t.Fatal(e)
	}
	defer func() { close(release); client.Close(); server.Close() }()
	for client.Snapshot().Ready != 2 || server.Snapshot().Ready != 2 {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	armed.Store(true)
	key := bytes.Repeat([]byte{9}, 32)
	go ServeWithOptions(ctx, server, "rc14floor", key, func(context.Context, string, string) (net.Conn, error) { dials.Add(1); return nil, ErrClosed }, ServerOptions{AdaptiveAccounts: true, AccountCeiling: func(int) {}, InitialAccountGrant: func() []string { return []string{accounts[0].ID, accounts[1].ID} }, AttachTimeout: 4 * time.Second})
	attempt, finish := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer finish()
	s, e := ConnectAdaptive(attempt, client, "rc14floor", key, 2)
	if s != nil {
		s.Close()
		t.Fatal("one-lane startup returned a session")
	}
	if e == nil || dials.Load() != 0 {
		t.Fatalf("unexpected result %v, dials=%d", e, dials.Load())
	}
	if blocked.Load() == 0 {
		t.Fatal("fault not exercised")
	}
	t.Logf("one-lane failure rejected: %v", e)
}

func TestRC14ColdBootstrapWithSlowLogins(t *testing.T) {
	var armed atomic.Bool
	armed.Store(true)
	var blocked atomic.Int32
	release := make(chan struct{})
	accounts, _ := applicationMailServerAccounts(t, true, false, func(s imapserver.Session) imapserver.Session {
		return &rc14SlowRoleLogin{s, &armed, release, &blocked, func(u string) bool { return u == "fixture0" || u == "fixture1" }}
	}, nil, 8)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	server, e := NewIMAPLink(ctx, "rc14cold", accounts, false)
	if e != nil {
		t.Fatal(e)
	}
	client, e := NewIMAPLink(ctx, "rc14cold", accounts, true)
	if e != nil {
		server.Close()
		t.Fatal(e)
	}
	defer func() { close(release); client.Close(); server.Close() }()
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	key := bytes.Repeat([]byte{4}, 32)
	go ServeWithOptions(ctx, server, "rc14cold", key, nil, ServerOptions{AdaptiveAccounts: true, AccountCeiling: func(int) {}, InitialAccountGrant: func() []string { return ids }, AttachTimeout: 12 * time.Second})
	boot, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	s, e := ConnectAdaptive(boot, client, "rc14cold", key, 8)
	if e != nil {
		t.Fatalf("cold start after %s: %v", time.Since(start), e)
	}
	defer s.Close()
	if client.verifiedReadyCount(s.cipher.id) < 2 {
		t.Fatal("false ready")
	}
	if _, e = s.Ping(boot); e != nil {
		t.Fatal(e)
	}
	t.Logf("cold start and authenticated echo %s, stalled LOGINs=%d", time.Since(start), blocked.Load())
}

func TestRC14GrantIsNotProofAndAckIsAccountChallengeBound(t *testing.T) {
	id := SessionID{14}
	other := SessionID{13}
	l := &IMAPLink{attached: id, grantSession: id, peerSession: id, grant: map[string]bool{"a": true, "b": true}, peers: map[string]bool{}, routeChallenges: map[string]uint64{"a": 42, "b": 43}, receivedRoutes: map[receivedRoute]string{}}
	l.adaptiveAccounts.Store(true)
	l.client = true
	s := &Session{cipher: &cipherPair{id: id}}
	if !l.peerAllows("b", id) || l.peerAllows("c", id) || l.verifiedReadyCount(id) != 0 {
		t.Fatal("grant/prepare confused with readiness")
	}
	l.receivedRoutes[receivedRoute{id, 77}] = "b"
	f := frame{kind: frameRouteReady, offset: 42, data: []byte("a")}
	if s.handleReadyRoute(l, f, 77) || l.peers["a"] {
		t.Fatal("wrong physical account acknowledged")
	}
	l.receivedRoutes[receivedRoute{id, 77}] = "a"
	f.offset = 41
	if s.handleReadyRoute(l, f, 77) || l.peers["a"] {
		t.Fatal("wrong challenge acknowledged")
	}
	f.offset = 42
	l.peerSession = other
	if s.handleReadyRoute(l, f, 77) || l.peers["a"] {
		t.Fatal("stale generation acknowledged")
	}
	l.peerSession = id
	if !s.handleReadyRoute(l, f, 77) || !l.peers["a"] || !l.routeAcks["a"] {
		t.Fatal("valid proof rejected")
	}
	if l.verifiedReadyCount(id) != 0 {
		t.Fatal("proof with absent local roles counted ready")
	}
}
