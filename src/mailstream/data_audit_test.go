package mailstream

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// Simulate an IMAP peer which accepts IDLE but never sends updates, even at
// the command boundary. Only a fresh selection can discover a final APPEND.
type silentIdlePeer struct {
	imapserver.Session
	selected *atomic.Int32
	idle     chan<- struct{}
}

func (s *silentIdlePeer) Select(folder string, options *imap.SelectOptions) (*imap.SelectData, error) {
	d, err := s.Session.Select(folder, options)
	if err == nil {
		s.selected.Add(1)
	}
	return d, err
}

func (s *silentIdlePeer) Poll(*imapserver.UpdateWriter, bool) error { return nil }
func (s *silentIdlePeer) Idle(_ *imapserver.UpdateWriter, stop <-chan struct{}) error {
	select {
	case s.idle <- struct{}{}:
	default:
	}
	<-stop
	return nil
}

func TestDataIdleSelectionFindsSilentFinalAppend(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var selects atomic.Int32
	idle := make(chan struct{}, 1)
	accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session {
		return &silentIdlePeer{s, &selects, idle}
	})
	reader, e := openMailPipe(ctx, accounts[0])
	if e != nil {
		t.Fatal(e)
	}
	defer reader.close()
	writer, e := openMailPipe(ctx, accounts[0])
	if e != nil {
		t.Fatal(e)
	}
	defer writer.close()
	const name = "itom-quiet-data"
	if _, e = reader.selectLog(name, false); e != nil {
		t.Fatal(e)
	}
	reader.rotate = func(context.Context) error { return ErrClosed }
	out := make(chan []byte, 2)
	stopped := make(chan error, 1)
	go func() { stopped <- reader.receive(ctx, out) }()
	defer func() {
		cancel()
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Error("idle reader did not stop")
		}
	}()
	// Let two verified empty audits complete. No second message will wake it.
	for {
		select {
		case <-idle:
		case <-ctx.Done():
			t.Fatal("reader never audited empty tail")
		}
		if selects.Load() >= 3 {
			break
		}
	}
	packet := append(header(sealed, SessionID{1}, 1), []byte("last message")...)
	before := selects.Load()
	cmd, e := writer.startAppend(name, encodeMail(packet))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = cmd.Wait(); e != nil {
		t.Fatal(e)
	}
	select {
	case got := <-out:
		if !bytes.Equal(packet, got) || selects.Load() <= before {
			t.Fatal("missing data or selection proof")
		}
	case <-time.After(time.Second):
		t.Fatal("tail stranded without EXISTS")
	}
}

func TestDataIdleSelectionInterval(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []struct{ service, active time.Duration }{
		{0, 25 * ms}, {2 * ms, 25 * ms}, {12 * ms, 48 * ms}, {25 * ms, 100 * ms}, {time.Second, 100 * ms},
	} {
		if got := dataAuditInterval(tc.service, false); got != tc.active {
			t.Fatalf("service %v active wait %v", tc.service, got)
		}
		if got := dataAuditInterval(tc.service, true); got != 100*ms {
			t.Fatalf("service %v quiet wait %v", tc.service, got)
		}
	}
}
