package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRC5RoutesReloadAndFailClosed(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "egress.json")
	routes, err := OpenRoutes(path)
	if err != nil {
		t.Fatal(err)
	}
	if routes.RouteMode() != "direct" {
		t.Fatal("fresh route not direct")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	directCalls := 0
	direct := func(context.Context, string) (net.Conn, error) {
		directCalls++
		return nil, errors.New("test direct route")
	}
	if _, err := routes.Dial(ctx, "example.com:443", direct); err == nil || directCalls != 1 {
		t.Fatal("absent route did not use configured direct mode")
	}
	ln, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg, err := SetAddresses(Config{}, ln.LocalAddr().String(), ln.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- ServeWithDial(ctx, cfg, ln, func(context.Context, string, string) (net.Conn, error) {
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
	public, err := Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	write := func(raw []byte) {
		t.Helper()
		temp := path + ".new"
		if err := os.WriteFile(temp, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(temp, path); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	write(raw)
	if routes.RouteMode() != "encrypted_required" {
		t.Fatal("configured route not recognized")
	}
	c, err := routes.Dial(ctx, "example.com:443", direct)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	exchange := func(c net.Conn) {
		t.Helper()
		c.SetDeadline(time.Now().Add(time.Second))
		if _, err := c.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		var b [2]byte
		if _, err := io.ReadFull(c, b[:]); err != nil || string(b[:]) != "ok" {
			t.Fatal("live route broken", err)
		}
	}
	exchange(c)
	// An invalid replacement or missing config must never bypass the required
	// encrypted route, and must not tear down the already-owned stream.
	write([]byte("invalid configuration"))
	if routes.RouteMode() != "blocked" {
		t.Fatal("malformed route not blocked")
	}
	if conn, err := routes.Dial(ctx, "example.com:443", direct); conn != nil || err == nil {
		t.Fatal("malformed replacement accepted")
	}
	exchange(c)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if routes.RouteMode() != "blocked" {
		t.Fatal("removed route not blocked")
	}
	if conn, err := routes.Dial(ctx, "example.com:443", direct); conn != nil || err == nil {
		t.Fatal("removed configuration bypassed")
	}
	exchange(c)
	if _, err := OpenRoutes(path); err == nil {
		t.Fatal("restart downgraded missing required route")
	}
	write(raw)
	restarted, err := OpenRoutes(path)
	if err != nil || restarted.RouteMode() != "encrypted_required" {
		t.Fatal("restored route not recovered on restart", err)
	}
	next, err := routes.Dial(ctx, "example.com:443", direct)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	exchange(next)
	if directCalls != 1 {
		t.Fatal("unexpected direct fallback", directCalls)
	}
}
