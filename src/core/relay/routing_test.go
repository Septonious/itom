package relay

import (
	"context"
	"encoding/json"
	"errors"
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
