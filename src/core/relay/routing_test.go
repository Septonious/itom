package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"itom.local/core/datagram"
	"itom.local/core/exitpolicy"
)

func TestSelectiveRouteNeverFallsThrough(t *testing.T) {
	root := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := SetAddresses(Config{}, ln.Addr().String(), ln.Addr().String())
	ln.Close()
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, v any) {
		t.Helper()
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(root, name), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("egress.json", pairing)
	write(exitpolicy.File, exitpolicy.Config{Mode: exitpolicy.Selective, Manual: []string{"site.example", "192.0.2.0/24"}})
	routes, err := OpenManagedRoutes(t.Context(), filepath.Join(root, "egress.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if routes.RouteMode() != "selective" {
		t.Fatal(routes.RouteMode())
	}
	direct := errors.New("direct")
	udp, _ := datagram.Host(netip.MustParseAddr("192.0.2.2"))
	calls := 0
	for _, c := range []struct {
		host, name string
		wantDirect bool
	}{
		{"203.0.113.1:443", "other.example", true},
		{"203.0.113.1:443", "app.site.example", false},
		{udp + ":443", "", false},
		{RTTTarget, "", false},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		_, e := routes.DialNamed(ctx, c.host, c.name, func(context.Context, string) (net.Conn, error) { calls++; return nil, direct })
		cancel()
		if e == nil || errors.Is(e, direct) != c.wantDirect {
			t.Fatalf("%s %s: %v", c.host, c.name, e)
		}
	}
	counts := routes.NegotiationCounts()
	if calls != 1 || counts["policy_direct"] != 1 || counts["policy_exit"] != 2 {
		t.Fatal(calls, counts)
	}
}

// Exercise both protocols on the same numeric address. A manual suffix
// selects the encrypted path. An unrelated name must stay on the ingress.
func TestSelectiveRoutePairedTLSBothProtocols(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg, e := SetAddresses(Config{}, ln.Addr().String(), ln.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	pairing, e := Export(cfg)
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	setup := map[string]any{"egress.json": pairing, exitpolicy.File: exitpolicy.Config{Mode: exitpolicy.Selective, Manual: []string{"site.example"}}}
	for file, v := range setup {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(root, file), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	dialed := make(chan string, 2)
	done := make(chan error, 1)
	go func() {
		done <- ServeWithDial(ctx, cfg, ln, func(_ context.Context, network, addr string) (net.Conn, error) {
			dialed <- network + " " + addr
			a, b := net.Pipe()
			go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
			return a, nil
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	routes, e := OpenManagedRoutes(ctx, filepath.Join(root, "egress.json"), nil)
	if e != nil {
		t.Fatal(e)
	}
	directErr := errors.New("direct")
	direct := func(context.Context, string) (net.Conn, error) { return nil, directErr }
	ip := "203.0.113.80"
	udp, _ := datagram.Host(netip.MustParseAddr(ip))
	for _, c := range []struct{ network, host, payload string }{{"tcp", ip, "hello"}, {"udp", udp, "\x00\x05hello"}} {
		target := c.host + ":443"
		if _, e = routes.DialNamed(ctx, target, "other.example", direct); !errors.Is(e, directErr) {
			t.Fatal(c.network, e)
		}
		conn, e := routes.DialNamed(ctx, target, "api.site.example", direct)
		if e != nil {
			t.Fatal(e)
		}
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, e = conn.Write([]byte(c.payload)); e != nil {
			t.Fatal(e)
		}
		got := make([]byte, len(c.payload))
		_, e = io.ReadFull(conn, got)
		conn.Close()
		if e != nil || string(got) != c.payload {
			t.Fatal(c.network, e, got)
		}
		if got := <-dialed; got != c.network+" "+ip+":443" {
			t.Fatal(got)
		}
	}
}
