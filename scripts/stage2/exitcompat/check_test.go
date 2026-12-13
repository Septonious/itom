// Loaded into the manager package by run.py via a temporary Go overlay.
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

	old "itom.local/core/legacyrelay"
	"itom.local/core/relay"
)

func exit170Listener(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

// Exchange more than the 512 KiB credit window, with a reply after FIN.
func exit170Transfer(t *testing.T, conn net.Conn, origin net.Listener) {
	t.Helper()
	defer conn.Close()
	buf := bytes.Repeat([]byte("ITOM mixed-generation relay"), 32768)
	done := make(chan error, 1)
	deadline := time.Now().Add(8 * time.Second)
	go func() {
		c, err := origin.Accept()
		if err != nil {
			done <- err
			return
		}
		defer c.Close()
		c.SetDeadline(deadline)
		got, err := io.ReadAll(io.LimitReader(c, int64(len(buf)+1)))
		if err == nil && !bytes.Equal(got, buf) {
			err = errors.New("upload differs")
		}
		if err == nil {
			_, err = c.Write(got)
		}
		done <- err
	}()
	conn.SetDeadline(deadline)
	if _, err := conn.Write(buf); err != nil {
		t.Fatal(err)
	}
	if err := conn.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	reply, err := io.ReadAll(io.LimitReader(conn, int64(len(buf)+1)))
	if err != nil || !bytes.Equal(reply, buf) {
		t.Fatalf("download %d bytes: %v", len(reply), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestExit170BothDirections(t *testing.T) {
	for _, legacyServer := range []bool{true, false} {
		name := "newPrimary"
		if !legacyServer {
			name = "newExit"
		}
		t.Run(name, func(t *testing.T) {
			ln, origin := exit170Listener(t), exit170Listener(t)
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			address := ln.Addr().String()
			previous, err := old.SetAddresses(old.Config{}, address, address)
			if err != nil {
				t.Fatal(err)
			}
			home := t.TempDir()
			path := filepath.Join(home, "exit.json")
			if err = writePrivate(path, previous); err != nil {
				t.Fatal(err)
			}
			current, err := relay.Load(path)
			if err != nil || current.ExitSeed != previous.ExitSeed || current.ExitPublic != previous.ExitPublic || current.Key != previous.Key {
				t.Fatal("old private configuration changed", err)
			}
			target := origin.Addr().String()
			local := func(c context.Context, network, addr string) (net.Conn, error) {
				if network != "tcp" || addr != target {
					t.Error("unexpected target")
					return nil, relay.ErrTarget
				}
				return (&net.Dialer{}).DialContext(c, network, addr)
			}
			done := make(chan error, 1)
			go func() {
				if legacyServer {
					done <- old.ServeWithDial(ctx, previous, ln, local)
				} else {
					done <- relay.ServeWithDial(ctx, current, ln, local)
				}
			}()
			defer func() {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(4 * time.Second):
					t.Error("exit did not stop")
				}
			}()
			if !legacyServer {
				pub, err := relay.Export(current)
				if err != nil {
					t.Fatal(err)
				}
				pubPath := filepath.Join(home, "egress.json")
				if err = writePrivate(pubPath, pub); err != nil {
					t.Fatal(err)
				}
				loaded, err := old.Load(pubPath)
				if err != nil {
					t.Fatal(err)
				}
				primary, err := old.New(loaded)
				if err != nil {
					t.Fatal(err)
				}
				conn, err := primary.Connect(ctx, target)
				if err != nil {
					t.Fatal(err)
				}
				exit170Transfer(t, conn, origin)
				return
			}
			pub, err := old.Export(previous)
			if err != nil {
				t.Fatal(err)
			}
			entry, err := json.Marshal(pub)
			if err != nil || bytes.Contains(entry, []byte(previous.ExitSeed)) {
				t.Fatal("invalid export")
			}
			ui := New(home)
			ui.In = bufio.NewReader(bytes.NewReader(append(entry, '\n')))
			if err := ui.importExit(func(ctx context.Context, d *relay.Dialer) error {
				c, err := d.Connect(ctx, target)
				if err != nil {
					return err
				}
				exit170Transfer(t, c, origin)
				if d.AdvertisesUDP() {
					t.Fatal("UDP incorrectly advertised")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var status bytes.Buffer
			ui.Out = &status
			if err := ui.routeStatus(); err != nil || !strings.Contains(status.String(), "TCP-only") {
				t.Fatal("missing route limitation", err)
			}
			routes, err := relay.OpenRoutes(filepath.Join(home, "egress.json"))
			if err != nil {
				t.Fatal(err)
			}
			direct := func(context.Context, string) (net.Conn, error) { t.Fatal("direct fallback"); return nil, nil }
			if _, err := routes.Dial(ctx, "203.0.113.55.udp.itom.invalid:443", direct); !errors.Is(err, relay.ErrUDPUnsupported) {
				t.Fatal(err)
			}
			c, err := routes.Dial(ctx, target, direct)
			if err != nil {
				t.Fatal(err)
			}
			exit170Transfer(t, c, origin)
			if os.Getenv("ITOM_TEST_EXIT_ECHO") == "1" {
				conn, err := routes.Dial(ctx, relay.RTTTarget, direct)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(3 * time.Second))
				var challenge [relay.RTTNonceBytes]byte
				challenge[0] = 77
				if _, err = conn.Write(challenge[:]); err != nil {
					t.Fatal(err)
				}
				var got [relay.RTTNonceBytes + 1]byte
				if _, err = io.ReadFull(conn, got[:]); err != nil || got[0] != relay.RTTExit || !bytes.Equal(got[1:], challenge[:]) {
					t.Fatal("exit echo", err)
				}
			}
		})
	}
}
