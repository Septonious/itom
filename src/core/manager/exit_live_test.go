package manager

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"itom.local/core/exitpolicy"
	"itom.local/core/relay"
)

// Exercise the actual policy watcher through the CLI. Keep the paired listener
// local and offline so an exit selection cannot succeed via implicit fallback.
func TestExitMenuLiveReload(t *testing.T) {
	root := t.TempDir()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	ln.Close()
	cfg, err := relay.SetAddresses(relay.Config{}, address, address)
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := relay.Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "egress.json")
	if err = writePrivate(path, pairing); err != nil {
		t.Fatal(err)
	}
	if err = writePrivate(filepath.Join(root, exitpolicy.File), exitpolicy.Config{Mode: exitpolicy.Direct, Manual: []string{"site.test"}}); err != nil {
		t.Fatal(err)
	}
	routes, err := relay.OpenManagedRoutes(t.Context(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, wantDirect bool) {
		t.Helper()
		direct := errors.New("used direct")
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := routes.DialNamed(ctx, "203.0.113.1:443", name, func(context.Context, string) (net.Conn, error) { return nil, direct })
		if err == nil || errors.Is(err, direct) != wantDirect {
			t.Fatalf("%s %s want direct=%t, err %v", routes.RouteMode(), name, wantDirect, err)
		}
	}
	check("site.test", true)
	for _, tc := range []struct {
		key, want                  string
		matchedDirect, otherDirect bool
	}{
		{"1", "selective", false, true},
		{"2", "encrypted_required", false, false},
		{"0", "direct", true, true},
	} {
		exitSelection(t, root, tc.key+"\ny\n", true)
		deadline := time.Now().Add(4 * time.Second)
		for routes.RouteMode() != tc.want {
			if time.Now().After(deadline) {
				t.Fatalf("mode %s never loaded, got %s", tc.want, routes.RouteMode())
			}
			time.Sleep(20 * time.Millisecond)
		}
		check("sub.site.test", tc.matchedDirect)
		check("other.test", tc.otherDirect)
	}
	// One selective match and both Full requests must reach the exit branch.
	if n := routes.NegotiationCounts()["policy_exit"]; n != 3 {
		t.Fatalf("exit selections = %d, want 3", n)
	}
}
