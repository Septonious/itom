package mailstream

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestRC7RolePathTracksReplacementAndNoop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1)
	first, e := openMailPipe(ctx, a[0])
	if e != nil {
		t.Fatal(e)
	}
	defer first.close()
	start := time.Now()
	e = first.client.Noop().Wait()
	first.recordNoop(start, e)
	if e != nil {
		t.Fatal(e)
	}
	p := first.pathSnapshot("control_write")
	host, _, e := net.SplitHostPort(p.Connection.Peer)
	if e != nil || host != "127.0.0.1" || p.Connection.ID == 0 || p.LastNoop == nil || !p.LastNoop.OK || p.LastNoop.StartedNS != start.UnixNano() {
		t.Fatalf("invalid path: %+v", p)
	}
	link := &IMAPLink{reclaimer: NewReclamationCoordinator()}
	link.accounts = []*mailAccountState{{link: link, controlWriter: first}}
	plain := link.Snapshot().Lines[0].Paths[0]
	live := link.TraceSnapshot().Lines[0].Paths[0]
	if plain.CurrentTCP != nil || live.Connection.ID != plain.Connection.ID ||
		plain.InitialTCP != nil && (live.CurrentTCP == nil || live.CurrentTCP == plain.InitialTCP) {
		t.Fatal("sampling reused the login snapshot or ran outside a trace")
	}
	first.close()
	second, e := openMailPipe(ctx, a[0])
	if e != nil {
		t.Fatal(e)
	}
	defer second.close()
	q := second.pathSnapshot("control_write")
	if q.Connection.ID == p.Connection.ID || q.Connection.Peer != p.Connection.Peer || q.LastNoop != nil {
		t.Fatal("replacement inherited stale observation")
	}
}
