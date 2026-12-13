package manager

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"itom.local/core/relay"
)

const (
	exitUnit     = "itom-exit.service"
	exitBinary   = "/usr/local/bin/itom-exit"
	exitUnitFile = "/etc/systemd/system/" + exitUnit
	exitState    = "/var/lib/itom-exit"
)

func exitUnitContents() []byte {
	return []byte(strings.Join([]string{"[Unit]", "Description=ITOM encrypted exit", "After=network-online.target", "[Service]", "ExecStart=/usr/local/bin/itom-exit exit", "Restart=on-failure", "UMask=0077", "NoNewPrivileges=yes", "[Install]", "WantedBy=multi-user.target", ""}, "\n"))
}

func writePrivate(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicFile(path, append(b, '\n'), 0600)
}
func (u *UI) RunExit() error {
	if err := os.MkdirAll(u.State, 0700); err != nil {
		return err
	}
	for {
		fmt.Fprintln(u.Out, "ITOM exit manager · TLS over TCP\n1. Set up exit\n2. Start exit\n3. Stop exit\n4. Export configuration\n5. Update exit from newest ITOM .bin in /tmp\n6. Uninstall exit from this server\n0. Quit")
		choice, err := u.ask("Selection")
		if err != nil {
			return err
		}
		path := filepath.Join(u.State, "exit.json")
		switch choice {
		case "0":
			return nil
		case "1":
			err = u.setupExit(path)
		case "2":
			if _, err = relay.Load(path); err == nil {
				err = boundedSystemctl(u.Out, "start", exitUnit)
			}
		case "3":
			err = boundedSystemctl(u.Out, "stop", exitUnit)
		case "4":
			var c relay.Config
			if c, err = relay.Load(path); err == nil {
				if c, err = relay.Export(c); err == nil {
					err = json.NewEncoder(u.Out).Encode(c)
				}
			}
		case "5":
			err = InstallLatestExitUpload(u.Out)
		case "6":
			var removed bool
			removed, err = u.ConfirmExitRemoval()
			if removed {
				return nil
			}
		default:
			err = errors.New("enter a menu number")
		}
		if err != nil {
			fmt.Fprintln(u.Out, "Error:", err)
		}
	}
}
func (u *UI) setupExit(path string) error {
	c, err := relay.Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	address, err := u.ask("External TCP host:port")
	if err != nil {
		return err
	}
	listen, err := u.ask("Listen TCP host:port (e.g. 0.0.0.0:5443)")
	if err != nil {
		return err
	}
	local, _, _ := net.SplitHostPort(listen)
	remote, _, _ := net.SplitHostPort(address)
	if (net.ParseIP(local).IsLoopback() || strings.EqualFold(local, "localhost")) && !(net.ParseIP(remote).IsLoopback() || strings.EqualFold(remote, "localhost")) {
		return errors.New("loopback accepts local connections only. Choose a reachable listen address")
	}
	c, err = relay.SetAddresses(c, listen, address)
	if err != nil {
		return err
	}
	if err = writePrivate(path, c); err == nil {
		fmt.Fprintln(u.Out, "Saved. Stop and start the exit service to apply changes.")
	}
	return err
}

type exitCheck struct {
	Protocol string
	At       time.Time
	Address  string
	Result   string
}

func readPairing(in *bufio.Reader) (relay.Config, error) {
	var c relay.Config
	var b bytes.Buffer
	for b.Len() < 65536 {
		line, err := in.ReadSlice('\n')
		if len(line) > 65536-b.Len() {
			break
		}
		b.Write(line)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		d := json.NewDecoder(bytes.NewReader(b.Bytes()))
		d.DisallowUnknownFields()
		parseErr := d.Decode(&c)
		if parseErr == nil {
			if d.Decode(new(any)) != io.EOF || c.Version != 2 || c.ExitSeed != "" || c.Listen != "" {
				return c, errors.New("expected one exported exit pairing")
			}
			return c, nil
		}
		if !errors.Is(parseErr, io.ErrUnexpectedEOF) && !errors.Is(parseErr, io.EOF) {
			return c, errors.New("invalid exit pairing JSON")
		}
		if err != nil {
			return c, err
		}
	}
	return c, errors.New("exit pairing exceeds 64 KiB")
}

// Verify an independent HTTPS response through the candidate. An authenticated
// TLS handshake alone cannot establish that destination routing works.
func verifyExit(ctx context.Context, d *relay.Dialer) error {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) { return d.Connect(ctx, addr) }, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://example.com/", nil)
	if err != nil {
		return err
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		return err
	}
	return response.Body.Close()
}
func (u *UI) importExit(verify func(context.Context, *relay.Dialer) error) error {
	cfg, err := readPairing(u.In)
	if err != nil {
		return err
	}
	d, err := relay.New(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	err = verify(ctx, d)
	if err == nil {
		path := filepath.Join(u.State, "egress.json")
		if err = relay.RequireConfiguredRoute(path); err == nil {
			err = writePrivate(path, cfg)
		}
	}
	check := exitCheck{Protocol: relay.Protocol, At: time.Now().UTC(), Address: cfg.Address, Result: "verified"}
	if err != nil {
		check.Result = err.Error()
	} else {
		check.Result = "TLS over TCP verified with a TCP destination"
	}
	recordErr := writePrivate(filepath.Join(u.State, "exit-check.json"), check)
	return errors.Join(err, recordErr)
}
func (u *UI) routeStatus() error {
	c, err := relay.Load(filepath.Join(u.State, "egress.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		if _, markerErr := os.Lstat(filepath.Join(u.State, "egress.json.required")); !errors.Is(markerErr, os.ErrNotExist) {
			return errors.New("required egress configuration missing; new streams blocked")
		}
		fmt.Fprintln(u.Out, "No exit configuration present (fresh startup uses direct routing)")
	case err != nil:
		return err
	default:
		fmt.Fprintln(u.Out, "Configured exit (TLS over TCP):", c.Address)
		if err := u.exitPolicyStatus(); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(filepath.Join(u.State, "exit-check.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var check exitCheck
	if err = json.Unmarshal(b, &check); err != nil {
		return err
	}
	if check.Protocol != relay.Protocol {
		fmt.Fprintln(u.Out, "Previous check used a different transport. Import the pairing again to verify TLS over TCP.")
		return nil
	}
	fmt.Fprintf(u.Out, "Last routing check: %s  %s  %s\n", check.At.Format(time.RFC3339), check.Address, check.Result)
	return nil
}
func (u *UI) exitRouting() error {
	fmt.Fprintln(u.Out, `1. Import exit JSON and verify route
2. Show routing status
3. Show forwarding rules
4. Replace GeoIP and GeoSite selectors
5. Replace manual list
6. Restore default selective preset
7. Forward everything
8. Disable forwarding (direct)
9. Enable selective forwarding
10. Refresh GeoData now
11. Check a route
0. Back`)
	s, err := u.ask("Selection")
	if err != nil {
		return err
	}
	switch s {
	case "0":
		return nil
	case "1":
		fmt.Fprintln(u.Out, "Paste the exported JSON and press Enter.")
		err = u.importExit(verifyExit)
		return errors.Join(err, u.routeStatus())
	case "2":
		return u.routeStatus()
	case "3", "4", "5", "6", "7", "8", "9", "10", "11":
		return u.manageExitPolicy(s)
	default:
		return errors.New("enter a menu number")
	}
}

func InstallExit() error {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return errors.New("exit installation requires Linux and root")
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(exitState, 0700); err != nil {
		return err
	}
	if err = atomicFile(exitBinary, data, 0755); err != nil {
		return err
	}
	if err = atomicFile(exitUnitFile, exitUnitContents(), 0644); err != nil {
		return err
	}
	if err = boundedSystemctl(os.Stdout, "daemon-reload"); err != nil {
		return err
	}
	fmt.Println("Installed. Run sudo itom-exit to configure and start the exit.")
	return nil
}
