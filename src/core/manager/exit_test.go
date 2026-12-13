package manager

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"itom.local/core/relay"
)

func TestVerifiedExitImportAndReload(t *testing.T) {
	ln, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := relay.SetAddresses(relay.Config{}, ln.LocalAddr().String(), ln.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := relay.Export(c)
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := json.MarshalIndent(pairing, "", "  ")
	if bytes.Contains(entry, []byte(c.ExitSeed)) {
		t.Fatal("export contains private exit seed")
	}
	ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
	defer stop()
	done := make(chan error, 1)
	go func() {
		done <- relay.ServeWithDial(ctx, c, ln, func(context.Context, string, string) (net.Conn, error) {
			a, b := net.Pipe()
			go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
			return a, nil
		})
	}()
	defer func() { stop(); <-done }()
	state := t.TempDir()
	path := filepath.Join(state, "egress.json")
	live, err := relay.OpenRoutes(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := New(state)
	input := func(b []byte) { ui.In = bufio.NewReader(strings.NewReader(string(b) + "\n")) }
	exchange := func(conn net.Conn) error {
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		if _, e := conn.Write([]byte("ok")); e != nil {
			return e
		}
		b := make([]byte, 2)
		_, e := io.ReadFull(conn, b)
		if e == nil && string(b) != "ok" {
			t.Fatal("corrupt payload")
		}
		return e
	}
	verify := func(ctx context.Context, d *relay.Dialer) error {
		conn, e := d.Connect(ctx, "example.com:443")
		if e != nil {
			return e
		}
		return exchange(conn)
	}
	input(entry)
	if err = ui.importExit(verify); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".required"); err != nil {
		t.Fatal("import did not persist route requirement", err)
	}
	var status bytes.Buffer
	ui.Out = &status
	if err := ui.routeStatus(); err != nil || !strings.Contains(status.String(), "QUIC over UDP verified") {
		t.Fatal("missing paired capability", err, status.String())
	}
	original, _ := os.ReadFile(path)
	wrong := pairing
	wrong.Key = strings.Repeat("a", 64)
	bad, _ := json.Marshal(wrong)
	input(bad)
	if err = ui.importExit(verify); err == nil {
		t.Fatal("wrong client identity accepted")
	}
	saved, _ := os.ReadFile(path)
	if !bytes.Equal(saved, original) {
		t.Fatal("failed verification replaced route")
	}
	direct := func(context.Context, string) (net.Conn, error) { return nil, errors.New("unexpected direct fallback") }
	conn, err := live.Dial(ctx, "example.com:443", direct)
	if err != nil {
		t.Fatal(err)
	}
	if err = exchange(conn); err != nil {
		t.Fatal(err)
	}
}

func TestExitRoutingStatusRequiresCurrentTransport(t *testing.T) {
	ui := New(t.TempDir())
	var out bytes.Buffer
	ui.Out = &out
	cfg, err := relay.SetAddresses(relay.Config{}, "127.0.0.1:5200", "127.0.0.1:5200")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := relay.Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(filepath.Join(ui.State, "egress.json"), pub); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(filepath.Join(ui.State, "exit-check.json"), exitCheck{Address: pub.Address, Result: "TCP verified"}); err != nil {
		t.Fatal(err)
	}
	if err := ui.routeStatus(); err != nil || !strings.Contains(out.String(), "verify QUIC over UDP") || strings.Contains(out.String(), "TCP verified") {
		t.Fatal(err, out.String())
	}
}
