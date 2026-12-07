package mailstream

import (
	"bytes"
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
)

type rc9DelayedLogin struct {
	imapserver.Session
	armed   *atomic.Bool
	entered chan struct{}
	release <-chan struct{}
}

func (s *rc9DelayedLogin) Login(user, password string) error {
	if s.armed.CompareAndSwap(true, false) {
		close(s.entered)
		<-s.release
	}
	return s.Session.Login(user, password)
}

func TestRC9DataWriterRecoveryKeepsPinnedControlLive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var armed atomic.Bool
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	accounts, _ := applicationMailServerAccounts(t, true, false, func(s imapserver.Session) imapserver.Session {
		return &rc9DelayedLogin{Session: s, armed: &armed, entered: entered, release: release}
	}, nil, 1)
	srv, err := NewIMAPLink(ctx, "rc9-writer-isolation", accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	cli, err := NewIMAPLink(ctx, "rc9-writer-isolation", accounts, true)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	key := bytes.Repeat([]byte{9}, 32)
	go Serve(ctx, srv, "rc9-writer-isolation", key, (&net.Dialer{}).DialContext, nil)
	session, err := Connect(ctx, cli, "rc9-writer-isolation", key)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	waitRetention(t, ctx, func() bool { return cli.Snapshot().Data == 1 && srv.Snapshot().Data == 1 }, "attachment")
	a := cli.accounts[0]
	a.mu.Lock()
	old, control, reader, data := a.writer, a.controlWriter, a.control, a.data
	a.mu.Unlock()
	if old == nil || control == nil {
		t.Fatal("missing writer")
	}
	// Release delayed LOGIN before joining either link, including on timeout.
	defer unblock()
	armed.Store(true)
	old.conn.NetConn().Close()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("DATA replacement did not start")
	}
	a.mu.Lock()
	isolated := a.writerRecovering && a.dataWriterRecovering && a.controlWriter == control && a.writer == nil
	a.mu.Unlock()
	if !isolated {
		t.Fatal("DATA failure interrupted independent CONTROL")
	}
	probeCtx, stop := context.WithTimeout(ctx, 2*time.Second)
	_, err = session.PingAccount(probeCtx, accounts[0].ID)
	stop()
	if err != nil {
		t.Fatal("pinned control probe while DATA login blocked", err)
	}
	probeCtx, stop = context.WithTimeout(ctx, 2*time.Second)
	_, err = session.Ping(probeCtx)
	stop()
	if err != nil {
		t.Fatal("adaptive control probe while DATA login blocked", err)
	}
	unblock()
	waitRetention(t, ctx, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return !a.writerRecovering && a.writer != nil && a.writer != old
	}, "DATA writer replacement")
	a.mu.Lock()
	preserved := a.controlWriter == control && a.control == reader && a.data == data && !a.failed && !a.dataWriterRecovering
	a.mu.Unlock()
	if !preserved {
		t.Fatal("replacement changed healthy roles")
	}
}
