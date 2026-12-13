//go:build linux

package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"itom.local/core/relay"
)

// Every destination is local. The real QUIC exit decrypts OPEN and chooses
// the fixture socket. No ingress resolver or public host participates.
func TestNativeVPNPairedExit(t *testing.T) { exerciseNativeVPN(t, true) }

func fieldExit(t *testing.T, root, https string) ExitRoute {
	t.Helper()
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := relay.SetAddresses(relay.Config{}, listener.LocalAddr().String(), listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	paired, err := relay.Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(paired)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "egress.json")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	routes, err := relay.OpenRoutes(path)
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		b := make([]byte, 65535)
		for {
			n, a, err := udp.ReadFrom(b)
			if err != nil {
				return
			}
			if _, err = udp.WriteTo(b[:n], a); err != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	dial := func(c context.Context, network, target string) (net.Conn, error) {
		var d net.Dialer
		switch network + " " + target {
		case "tcp 203.0.113.80:443":
			return d.DialContext(c, "tcp", https)
		case "udp 203.0.113.80:443":
			return d.DialContext(c, "udp4", udp.LocalAddr().String())

		}
		return nil, errors.New("fixture destination denied")
	}
	go func() { done <- relay.ServeWithDial(ctx, cfg, listener, dial) }()
	t.Cleanup(func() {
		routes.Close()
		cancel()
		udp.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("exit did not stop")
		}
	})
	return routes
}
