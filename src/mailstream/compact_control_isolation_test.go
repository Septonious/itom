package mailstream

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

type compactControlGate struct {
	imapserver.Session
	slow    bool
	armed   *atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (s *compactControlGate) Login(u, p string) error {
	s.slow = u == "fixture0"
	return s.Session.Login(u, p)
}
func (s *compactControlGate) Append(n string, r imap.LiteralReader, o *imap.AppendOptions) (*imap.AppendData, error) {
	if s.slow && strings.Contains(n, "-CU-") && s.armed.CompareAndSwap(true, false) {
		close(s.entered)
		<-s.release
	}
	return s.Session.Append(n, r, o)
}

// Block one physical CONTROL APPEND, rather than relying on a statistical
// timing threshold. A separate account probe must finish before release.
func TestRC5CompactControlWriterIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var armed atomic.Bool
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	accounts, _ := applicationMailServerAccounts(t, true, false, func(s imapserver.Session) imapserver.Session {
		return &compactControlGate{Session: s, armed: &armed, entered: entered, release: release}
	}, nil, 2)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPairGrant(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false), accounts[0].ID+","+accounts[1].ID)
	for _, p := range []*compactSessionIO{c, s} {
		cr, client := p.candidate.owner.registry, p.candidate.owner.client
		a := accounts[1]
		compactMust(t, p.addAccount(compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), false))
	}
	server, _, err := newCompactApplicationSession(ctx, s, nil)
	compactMust(t, err)
	client, _, err := newCompactApplicationSession(ctx, c, nil)
	compactMust(t, err)
	defer func() { unblock(); client.Close(); server.Close() }()
	// First wait until all slots are warmed and the baseline probe succeeds.
	_, err = client.PingAccount(ctx, accounts[1].ID)
	compactMust(t, err)
	armed.Store(true)
	slow := make(chan error, 1)
	go func() { _, err := client.PingAccount(ctx, accounts[0].ID); slow <- err }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("slow append did not enter")
	}
	fastCtx, stop := context.WithTimeout(ctx, 2*time.Second)
	_, err = client.PingAccount(fastCtx, accounts[1].ID)
	stop()
	if err != nil {
		t.Fatalf("independent probe blocked behind other account: %v", err)
	}
	select {
	case err := <-slow:
		t.Fatalf("gated probe finished before release: %v", err)
	default:
	}
	unblock()
	compactMust(t, <-slow)
}
