package mailstream

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestBootstrapReplyPrefersListeningAccount(t *testing.T) {
	id := SessionID{1}
	l := &IMAPLink{ctx: t.Context(), receivedRoutes: make(map[receivedRoute]string)}
	for _, name := range []string{"a", "b", "c"} {
		l.accounts = append(l.accounts, &mailAccountState{link: l, ready: true, config: MailAccount{ID: name}, fast: make(chan mailWork, 4)})
	}
	check := func(kind byte, session SessionID, want string) {
		t.Helper()
		a, err := l.sendClassMode(t.Context(), header(kind, session, 0), true, nil, false, false, false)
		if err != nil {
			t.Fatal(err)
		}
		if a.config.ID != want {
			t.Errorf("kind %d sent on %s, want %s", kind, a.config.ID, want)
		}
	}
	// A cold phone has a single reader. READY must not advance the reply
	// to the second account merely because ACCEPT used the first one.
	l.note("received", "a", header(hello, id, 0), 0, true)
	check(accept, id, "a")
	l.note("received", "a", header(sealed, id, 0), 0, true)
	check(sealed, id, "a")
	// On recovery the listening account can change.
	l.note("received", "b", header(hello, id, 0), 0, true)
	check(accept, id, "b")
	l.note("received", "b", header(sealed, id, 0), 0, true)
	l.accounts[1].writerRecovering = true
	check(sealed, id, "c")
	l.accounts[1].writerRecovering = false
	check(sealed, SessionID{2}, "b") // ordinary rotation, unrelated session
	if len(l.peers) != 0 || l.peerSession != (SessionID{}) {
		t.Fatal("route hint treated as peer proof")
	}
}

// Use actual TLS IMAP actors and a staged client. Warm only the first
// client reader before timing so provider setup is outside the measurement.
func TestBootstrapReplyStagedGrant(t *testing.T) {
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 8)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	const name = "stagedgrant"
	server, err := NewIMAPLink(ctx, name, accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := newIMAPLink(ctx, name, accounts, true, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for server.Snapshot().Ready != 8 || client.Snapshot().Ready != 1 {
		select {
		case <-ctx.Done():
			t.Fatal("failed to isolate bootstrap reader")
		case <-time.After(5 * time.Millisecond):
		}
	}
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	key := bytes.Repeat([]byte{7}, 32)
	go ServeWithOptions(ctx, server, name, key, nil, ServerOptions{AdaptiveAccounts: true, AccountCeiling: func(int) {}, InitialAccountGrant: func() []string { return ids }})
	var start time.Time
	var wait time.Duration
	var fallback bool
	client.SetDNSStartup(func(context.Context, *DNSConfig) {
		wait = time.Since(start)
		select {
		case <-client.bootstrapRelease:
			fallback = true
		default:
		}
	})
	s, err := ConnectAdaptiveWithProgress(ctx, client, name, key, 8, func(stage string) {
		if stage == "GRANT" {
			start = time.Now()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t.Logf("grant wait %.3f ms, fallback=%t", float64(wait)/float64(time.Millisecond), fallback)
	if wait <= 0 || fallback || client.verifiedReadyCount(s.cipher.id) < 2 {
		t.Fatal("grant missed staged reader or lacked verified pair")
	}
}
