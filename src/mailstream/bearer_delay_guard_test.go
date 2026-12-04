package mailstream

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestBearerDelayGuardRequiresSustainedEvidence(t *testing.T) {
	var guard bearerDelayGuard
	now := time.Now()
	sample := func(ms int, busy bool) bool {
		now = now.Add(2 * time.Second)
		return guard.observe(time.Duration(ms)*time.Millisecond, now, busy)
	}
	for _, ms := range []int{160, 900, 180, 400, 1100, 170} {
		if sample(ms, false) {
			t.Fatal("isolated spike switched the controller")
		}
	}
	now = now.Add(6 * time.Second)
	if sample(446, false) || sample(369, false) || !sample(405, false) || !guard.active {
		t.Fatal("sustained slow Wi-Fi samples did not activate constrained pacing")
	}
	for range 15 {
		if sample(155, true) {
			t.Fatal("RTT during active traffic released the guard")
		}
	}
	for range 9 {
		if sample(155, false) {
			t.Fatal("insufficient recovery changed the controller")
		}
	}
	if !sample(155, false) || guard.active {
		t.Fatal("quiet healthy link did not return to normal pacing")
	}
	if sample(1476, false) || !sample(1561, false) || !guard.active {
		t.Fatal("two severe delays did not protect the next load burst")
	}
}

type readerRetryDialer struct {
	attempts atomic.Int32
}

func (d *readerRetryDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if d.attempts.Add(1) <= 2 {
		return nil, errors.New("test reader reconnect refused")
	}
	return (&net.Dialer{}).DialContext(ctx, network, address)
}

func TestCompactReaderRetriesTransientReconnects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1)
	cfg := accounts[0]
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	owner := compactOwner(t, ctx, cfg, reg, false)
	client, _ := compactIOPair(t, ctx, cfg, reg, owner)
	dialer := new(readerRetryDialer)
	cfg.Dialer = dialer
	client.roster = &liveRoster{configs: map[string]MailAccount{cfg.ID: cfg}}
	reader := client.lanes[1].reader
	old := reader.currentPipe()
	readers := newCompactAsyncReaders(ctx, client, make(chan struct{}, 1))
	defer readers.stop()

	compactMust(t, readers.recoverReader(reader, old))
	if reader.currentPipe() == old || dialer.attempts.Load() != 3 {
		t.Fatal("the isolated reader was not replaced after two transient reconnect failures")
	}
}
