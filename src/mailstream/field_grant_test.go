package mailstream

import (
	"bytes"
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// Deliberately request the entire inventory to exercise server enforcement
// independently of the phone's default. Use real TLS, grants and IMAP roles.
func TestFieldAccountLimitAndReplacement(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 15)
	server, err := NewIMAPLink(ctx, "captest", accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := NewStagedStoredIMAPLink(ctx, "captest", accounts, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var ids []string
	for _, a := range accounts {
		ids = append(ids, a.ID)
	}
	var desired atomic.Pointer[[]string]
	desired.Store(&ids)
	var negotiated, inventory atomic.Int32
	key := bytes.Repeat([]byte{7}, 32)
	go ServeWithOptions(ctx, server, "captest", key, nil, ServerOptions{
		AdaptiveAccounts: true, AdaptiveAccountLimit: 8, AccountCeiling: func(int) {},
		AccountScope:        func(n int, scope []string) { negotiated.Store(int32(n)); inventory.Store(int32(len(scope))) },
		InitialAccountGrant: func() []string { return ids[:8] },
		LiveAccountGrant:    func() []string { return *desired.Load() },
	})
	session, err := ConnectAdaptive(ctx, client, "captest", key, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.NegotiatedAccountCeiling() != 8 || negotiated.Load() != 8 || inventory.Load() != 15 {
		t.Fatal(session.NegotiatedAccountCeiling(), negotiated.Load(), inventory.Load())
	}
	for _, l := range []*IMAPLink{server, client} {
		if _, err := l.knownGrant(ids[:9]); err == nil {
			t.Fatal("nine-account grant accepted")
		}
	}
	for _, target := range [][]string{ids[:8], ids[1:9], ids[7:15], ids[:8]} {
		desired.Store(&target)
		for {
			c := client.Snapshot()
			roles := c.Ready + c.ControlWriters + c.Writers + c.Data
			if roles > 32 || c.AllocatedAccounts > 8 || c.AllocatedAccounts < 2 {
				t.Fatalf("roles %d, allocated %d", roles, c.AllocatedAccounts)
			}
			server.mu.Lock()
			width := len(server.grant)
			stable := !server.grantChanging
			server.mu.Unlock()
			if width > 8 {
				t.Fatalf("union=%d", width)
			}
			match := roles == 32 && stable && !c.GrantChanging
			for _, l := range c.Lines {
				match = match && l.Allocated == slices.Contains(target, l.Account)
			}
			if match {
				break
			}
			if ctx.Err() != nil {
				t.Fatalf("replacement failed, target %v, client %d roles, server %d", target, roles, width)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := session.Ping(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
