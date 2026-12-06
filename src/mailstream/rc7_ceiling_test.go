package mailstream

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestRC7AuthenticatedAccountCeiling(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 8)
	server, err := NewIMAPLink(ctx, "ceilingtest", accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := NewIMAPLink(ctx, "ceilingtest", accounts, true)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	var negotiated atomic.Int32
	var desired atomic.Int32
	desired.Store(4)
	key := bytes.Repeat([]byte{7}, 32)
	go ServeWithOptions(ctx, server, "ceilingtest", key, nil, ServerOptions{
		AccountCeiling:      func(n int) { negotiated.Store(int32(n)) },
		InitialAccountGrant: func() []string { return ids[:4] },
		LiveAccountGrant:    func() []string { return ids[:desired.Load()] },
	})
	s, err := ConnectWithAccountCeiling(ctx, client, "ceilingtest", key, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if negotiated.Load() != 4 {
		t.Fatalf("authenticated ceiling %d", negotiated.Load())
	}
	if _, err := client.knownGrant(ids[:5]); err == nil {
		t.Fatal("oversize peer grant accepted")
	}
	if _, err := server.knownGrant(ids[:5]); err == nil {
		t.Fatal("oversize server grant accepted")
	}
	wait := func(n int) {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for {
			c, v := client.Snapshot(), server.Snapshot()
			if c.AllocatedAccounts == n && v.AllocatedAccounts == n && c.Ready == n && c.Data == n {
				break
			}
			if time.Now().After(deadline) || ctx.Err() != nil {
				t.Fatalf("want %d client=%d ready=%d data=%d server=%d", n, c.AllocatedAccounts, c.Ready, c.Data, v.AllocatedAccounts)
			}
			time.Sleep(25 * time.Millisecond)
		}
		if _, err := s.Ping(ctx); err != nil {
			t.Fatal(err)
		}
	}
	wait(4)
	desired.Store(3)
	wait(3)
	desired.Store(6)
	wait(4)
}
