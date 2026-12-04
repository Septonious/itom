package mailstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

type compactReaderFaultDialer struct {
	net.Dialer
	failuresRemaining atomic.Int32
	failures          atomic.Int32
}

func (d *compactReaderFaultDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	for remaining := d.failuresRemaining.Load(); remaining > 0; remaining = d.failuresRemaining.Load() {
		if d.failuresRemaining.CompareAndSwap(remaining, remaining-1) {
			d.failures.Add(1)
			return nil, errors.New("fixture: transient reader redial failure")
		}
	}
	return d.Dialer.DialContext(ctx, network, address)
}

func TestRC5CompactDiscoveredEndpointSameUserDevices(t *testing.T) {
	for _, pooled := range []bool{false, true} {
		name := "standalone"
		if pooled {
			name = "pooled"
		}
		t.Run(name, func(t *testing.T) { testRC5CompactEndpointDevices(t, pooled) })
	}
}
func testRC5CompactEndpointDevices(t *testing.T, pooled bool, wraps ...func(imapserver.Session) imapserver.Session) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	var wrap func(imapserver.Session) imapserver.Session
	if len(wraps) > 0 {
		wrap = wraps[0]
	}
	accounts, _ := applicationMailServerAccounts(t, true, false, wrap, nil, 3)
	clientAccounts := append([]MailAccount(nil), accounts...)
	readerFaults := make(map[string]*compactReaderFaultDialer, len(clientAccounts))
	for i := range clientAccounts {
		fault := new(compactReaderFaultDialer)
		clientAccounts[i].Dialer = fault
		readerFaults[clientAccounts[i].ID] = fault
	}
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	var discovery *CompactDiscovery
	if pooled {
		var err error
		discovery, err = OpenCompactDiscovery(ctx, r, accounts, 3)
		compactMust(t, err)
		defer discovery.Close()
	}
	psk := bytes.Repeat([]byte{0x62}, 32)
	connected := make(chan v160.Key, 2)
	var admitted atomic.Int32
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- ServeCompactEndpoint(ctx, r, "a7K9", psk, accounts, func(ctx context.Context, network, address string) (net.Conn, error) {
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				stop := context.AfterFunc(ctx, func() { b.Close() })
				defer stop()
				_, _ = io.Copy(b, b)
			}()
			return a, nil
		}, CompactEndpointOptions{Discovery: discovery, Admit: func(k v160.Key, bootstrap string) ([]string, func(), error) {
			if k.User != "a7K9" || bootstrap != accounts[0].ID {
				return nil, nil, v160.ErrProtocol
			}
			admitted.Add(1)
			return []string{accounts[0].ID, accounts[1].ID, accounts[2].ID}, func() { admitted.Add(-1) }, nil
		}, Connected: func(k v160.Key, s *Session) { connected <- k }})
	}()
	defer func() { cancel(); <-serverDone }()
	start := func() *CompactConnection {
		reg := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
		startup, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		conn, err := ConnectCompactEndpoint(startup, ctx, reg, "a7K9", psk, clientAccounts)
		compactMust(t, err)
		defer func() {
			if t.Failed() {
				conn.Close()
			}
		}()
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	a, b := start(), start()
	if a.Key() == b.Key() {
		t.Fatal("duplicate session identity")
	}
	for range 2 {
		select {
		case <-connected:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if admitted.Load() != 2 {
		t.Fatal("not independently admitted", admitted.Load())
	}
	exchange := func(c *CompactConnection, payload string) {
		d, err := c.Session.OpenTCP(ctx, "example.invalid:443")
		compactMust(t, err)
		defer d.Close()
		d.SetDeadline(time.Now().Add(5 * time.Second))
		_, err = d.Write([]byte(payload))
		compactMust(t, err)
		got := make([]byte, len(payload))
		_, err = io.ReadFull(d, got)
		compactMust(t, err)
		if string(got) != payload {
			t.Fatal("cross-session payload", string(got))
		}
	}
	// Keep the same origin stream open across every provider socket swap.
	conn, err := a.Session.OpenTCP(ctx, "example.invalid:443")
	compactMust(t, err)
	payload := []byte("before and after bearer change")
	echo := func() {
		compactMust(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
		_, e := conn.Write(payload)
		compactMust(t, e)
		got := make([]byte, len(payload))
		_, e = io.ReadFull(conn, got)
		compactMust(t, e)
		if !bytes.Equal(got, payload) {
			t.Fatal("stream corruption at migration")
		}
	}
	echo()
	before := make([]*mailPipe, len(a.roles))
	for i, m := range a.roles {
		before[i] = m.currentPipe()
	}
	compactMust(t, a.RebindPaths(ctx))
	echo()
	for i, m := range a.roles {
		if before[i] == m.currentPipe() {
			t.Fatal("role was not replaced")
		}
		select {
		case <-before[i].done:
		default:
			t.Fatal("old role leaked")
		}
	}
	// Lose a reader while the origin stream is open and reject the first two
	// replacement TCP dials. Use the same stream while the reader recovers.
	reader := a.io.lanes[1].reader
	old := reader.currentPipe()
	for i, m := range a.roles {
		before[i] = m.currentPipe()
	}
	fault := readerFaults[reader.id]
	fault.failuresRemaining.Store(2)
	old.close()
	echo()
	deadlineRepair := time.Now().Add(4 * time.Second)
	for reader.currentPipe() == old && time.Now().Before(deadlineRepair) {
		time.Sleep(10 * time.Millisecond)
	}
	if reader.currentPipe() == old {
		t.Fatalf("reader recovery: %v", a.Session.Err())
	}
	if count := fault.failures.Load(); count != 2 {
		t.Fatalf("reader did not recover from two failed redials: got %d", count)
	}
	for i, m := range a.roles {
		if m != reader && before[i] != m.currentPipe() {
			t.Fatal("reader recovery replaced an unrelated role")
		}
	}
	echo()
	// Field 4 lost the idle upload writers while the download still worked.
	// Replace two readied roles while the TCP stream is quiet so it can start
	// uploading without discovering a closed connection at its first APPEND.
	for i, m := range a.roles {
		before[i] = m.currentPipe()
	}
	deadWriters := []*compactMailbox{a.io.lanes[1].writer, a.io.lanes[3].writer}
	var deadPipes [2]*mailPipe
	for i, m := range deadWriters {
		deadPipes[i] = m.currentPipe()
		compactMust(t, deadPipes[i].client.Close())
	}
	deadlineRepair = time.Now().Add(4 * time.Second)
	for (deadWriters[0].currentPipe() == deadPipes[0] || deadWriters[1].currentPipe() == deadPipes[1]) && time.Now().Before(deadlineRepair) {
		time.Sleep(10 * time.Millisecond)
	}
	for i, m := range deadWriters {
		if m.currentPipe() == deadPipes[i] || !compactRoleReady(m) {
			t.Fatalf("DATA writer %d was not reopened while the stream was idle: %v", i, a.Session.Err())
		}
	}
	for i, m := range a.roles {
		if m != deadWriters[0] && m != deadWriters[1] && before[i] != m.currentPipe() {
			t.Fatal("DATA writer recovery replaced an unrelated role")
		}
	}
	echo()
	_ = conn.Close()
	exchange(a, "device A")
	exchange(b, "device B")
	_ = a.Close()
	exchange(b, "device B remains live")
	for _, account := range accounts {
		probeCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		_, err := b.Session.PingAccount(probeCtx, account.ID)
		stop()
		compactMust(t, err)
	}
	if _, err := b.Session.PingAccount(ctx, "ungranted"); err == nil {
		t.Fatal("ungranted probe succeeded")
	}
	if _, err := b.Session.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		tr := b.TraceSnapshot()
		var currentCommandRTTs int
		for _, line := range b.Snapshot().Lines {
			if line.Allocated && line.IMAPLatencyFresh && line.IMAPLatencyMillis > 0 {
				currentCommandRTTs++
			}
		}
		if tr != nil && tr.EventCount > 0 {
			probes, appends, reads := uint64(0), uint64(0), uint64(0)
			for _, lane := range tr.Lanes {
				probes += lane.Scheduler["probe"].Count
				appends += lane.Writer["append_tag"].Count
				reads += lane.Reader["fetch"].Count
			}
			if tr.Session != b.Key().Session.String() || tr.Side != "client" || len(tr.Lanes) != 6 {
				t.Fatal("invalid trace identity")
			}
			if probes >= 3 && appends > 0 && reads > 0 && currentCommandRTTs == len(accounts) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing probe, publication, fetch or IMAP command telemetry (%d/%d live command RTTs)", currentCommandRTTs, len(accounts))
		}
		time.Sleep(25 * time.Millisecond)
	}
	_ = b.Close()
}
