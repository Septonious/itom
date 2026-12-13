package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"itom.local/core/adminserver"
	"itom.local/core/manager"
	"itom.local/core/probe"
	"itom.local/core/relay"
	"itom.local/core/servercfg"
	"itom.local/core/tunnel"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"
)

const revision = tunnel.TransportRevision

func run(args []string) error {
	command := "menu"
	if len(args) > 0 {
		command = args[0]
		args = args[1:]
	}
	if command == "version" || command == "--version" {
		fmt.Println("ITOM", revision, runtime.GOOS, runtime.GOARCH, "manager", manager.BuildRevision)
		return nil
	}
	if command == "install" && filepath.Base(os.Args[0]) != "itom-exit" {
		return manager.Install()
	}
	if command == "update-from-tmp" {
		if len(args) != 0 {
			return errors.New("update-from-tmp takes no arguments")
		}
		if filepath.Base(os.Args[0]) == "itom-exit" {
			return manager.InstallLatestExitUpload(os.Stdout)
		}
		return manager.InstallLatestUpload(os.Stdout)
	}
	exitOnly := filepath.Base(os.Args[0]) == "itom-exit"
	if command == "install-exit" || (exitOnly && command == "install") {
		return manager.InstallExit()
	}
	if exitOnly && command == "uninstall" {
		if len(args) != 0 {
			return errors.New("itom-exit uninstall takes no arguments")
		}
		_, err := manager.New("/var/lib/itom-exit").ConfirmExitRemoval()
		return err
	}
	if exitOnly && command != "menu" && command != "exit" {
		return errors.New("use itom-exit to open the exit manager")
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	defaultState := "/var/lib/itom"
	if exitOnly {
		defaultState = "/var/lib/itom-exit"
	}
	state := flags.String("state", defaultState, "private state directory")
	profile := flags.String("profile", "", "CLI profile JSON")
	account := flags.String("account", "", "account ID or email (required for imap-check)")
	probeIP := flags.String("dial-ip", "", "temporary TCP endpoint override for imap-check; TLS hostname unchanged")
	probeSamples := flags.Int("samples", 1, "NOOP samples on one authenticated imap-check connection (1-10)")
	probeInterval := flags.Int("interval-ms", 250, "time between NOOPs (0-2000 ms)")
	to := flags.String("to", "", "offline DATA journal profile: data8, data12 or data16")
	mode := flags.String("mode", "", "server diagnostics: on or off; restart service to apply")
	uid := flags.String("uid", "", "client UID for traffic or message (default: all clients)")
	transaction := flags.String("transaction", "", "private admin rollback transaction")
	watch := flags.Bool("watch", false, "refresh traffic every second until Ctrl+C")
	message := flags.String("text", "", "current server message (maximum 2048 UTF-8 bytes)")
	clearMessage := flags.Bool("clear", false, "clear the current server message")
	exitConfig := flags.String("config", "", "private exit or egress JSON file")
	target := flags.String("target", "example.com:443", "authenticated egress probe destination")
	if e := flags.Parse(args); e != nil {
		return e
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	switch command {
	case "exit":
		path := *exitConfig
		if path == "" {
			path = filepath.Join(*state, "exit.json")
		}
		c, e := relay.Load(path)
		if e != nil {
			return e
		}
		if c.Listen == "" {
			return errors.New("exit listen address required")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		ln, e := net.ListenPacket("udp", c.Listen)
		if e != nil {
			return e
		}
		log.Print("event=encrypted_exit_listening transport=udp protocol=" + relay.Protocol + " address=" + ln.LocalAddr().String())
		metrics := &relay.Metrics{}
		done := make(chan struct{})
		go func() {
			defer close(done)
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					s := metrics.Snapshot()
					log.Printf("event=exit_runtime upload_bytes=%d download_bytes=%d active_connections=%d sampled_at_ms=%d", s.UploadBytes, s.DownloadBytes, s.ActiveConnections, time.Now().UnixMilli())
				}
			}
		}()
		e = relay.ServeMeasured(ctx, c, ln, metrics)
		stop()
		<-done
		return e
	case "egress-test":
		path := *exitConfig
		if path == "" {
			path = filepath.Join(*state, "egress.json")
		}
		c, e := relay.Load(path)
		if e != nil {
			return e
		}
		d, e := relay.New(c)
		if e != nil {
			return e
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		defer d.Close()
		conn, e := d.Connect(ctx, *target)
		if e != nil {
			return e
		}
		defer conn.Close()
		fmt.Println("Authenticated TCP destination reached over QUIC/UDP. Protocol: " + relay.Protocol)
		return nil
	case "admin-guard":
		return adminserver.RunGuard(*state, *transaction)
	case "message":
		changed := *clearMessage
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "text" {
				changed = true
			}
		})
		if *clearMessage && *message != "" {
			return errors.New("use either --text or --clear")
		}
		if *uid != "" {
			return manager.ClientMessage(*state, *uid, *message, changed, os.Stdout)
		}
		return manager.ServerMessage(*state, *message, changed, os.Stdout)
	case "traffic":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		return manager.ShowTraffic(ctx, *state, *uid, *watch, os.Stdout)
	case "uninstall":
		return manager.Uninstall(os.Stdout)
	case "diagnostics":
		cfg, e := servercfg.Load(filepath.Join(*state, "server.db"))
		if e != nil {
			return e
		}
		if *mode == "" {
			value := cfg.DiagnosticsMode
			if value == "" {
				value = "on"
			}
			fmt.Println("Server diagnostics:", value)
			return nil
		}
		if *mode != "on" && *mode != "off" {
			return errors.New("--mode on or off required")
		}
		cfg.DiagnosticsMode = *mode
		if e = servercfg.Update(filepath.Join(*state, "server.db"), func(c *servercfg.Config) error { c.DiagnosticsMode = *mode; return nil }); e != nil {
			return e
		}
		fmt.Println("Server diagnostics:", *mode, "; restart itom service to apply")
		return nil
	case "imap-check":
		cfg, e := servercfg.Load(filepath.Join(*state, "server.db"))
		if e != nil {
			return e
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		if *probeInterval < 0 || *probeInterval > 2000 {
			return errors.New("IMAP_CHECK_INTERVAL_RANGE_0_2000_MS")
		}
		return probe.CheckIMAPPath(ctx, cfg, *account, os.Stdout, *probeIP, *probeSamples, time.Duration(*probeInterval)*time.Millisecond)
	case "journal-profile":
		_ = to
		return errors.New("LEGACY_JOURNALS_PRESERVED: mailbox-stream does not migrate or refund v2 journal state")
	case "menu":
		if exitOnly {
			return manager.New(*state).RunExit()
		}
		return manager.New(*state).Run()
	case "serve":
		cfg, e := servercfg.Load(filepath.Join(*state, "server.db"))
		if e != nil {
			return e
		}
		// RC2 has one IMAP data plane. Never start a second carrier from
		// an old profile or allow a DNS-only profile to appear ready.
		if len(cfg.Accounts) < 2 {
			return errors.New("RC2 requires IMAP accounts")
		}
		cfg.DNS = nil
		if e = manager.VerifyCapacityState(*state); e != nil {
			return e
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		var logger func(string)
		if cfg.DiagnosticsMode != "off" {
			log.Printf("event=server_start revision=%s protocol=mailbox-stream-v3 accounts=%d users=%d", revision, len(cfg.Accounts), len(cfg.Users))
			logger = func(s string) { log.Print(s) }
		}
		if e = adminserver.RecoverGuard(*state); e != nil {
			return errors.New("ADMIN_GUARD_RECOVERY_FAILED")
		}
		admin := adminserver.New(ctx, *state)
		defer admin.Close()
		upstream, e := relay.OpenRoutesWithLog(filepath.Join(*state, "egress.json"), logger)
		if e != nil {
			return e
		}
		defer upstream.Close()
		e = tunnel.ServeManagedWithRoute(ctx, cfg, filepath.Join(*state, "tunnel-server"), logger, admin.Dial, upstream)
		if ctx.Err() != nil {
			e = withoutCancellation(e)
			if verifyErr := manager.VerifyCapacityState(*state); verifyErr != nil {
				return errors.Join(e, verifyErr)
			}
		}
		return e
	case "probe":
		if *profile == "" {
			return errors.New("--profile required")
		}
		p, e := servercfg.ReadProfile(*profile)
		if e != nil {
			return e
		}
		dir := *state
		if dir == "/var/lib/itom" {
			cache, e := os.UserCacheDir()
			if e != nil {
				return e
			}
			dir = filepath.Join(cache, "itom-probe", fmt.Sprintf("%x", p.Server), p.User.ID, *account)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		rtt, e := probe.RunClient(ctx, p, *account, dir)
		if e != nil {
			return e
		}
		fmt.Printf("Noise + IMAP roundtrip OK; account=%s RTT=%s\n", *account, rtt.Round(1e6))
		return nil
	default:
		return errors.New("commands: menu, serve, exit, egress-test, probe, imap-check, install, update-from-tmp, uninstall, traffic, message, version, journal-profile, diagnostics")
	}
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "ITOM:", e)
		os.Exit(1)
	}
}

// A normal stop is not a reason to hide an independent durable close error.
func withoutCancellation(err error) error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var rest []error
		for _, e := range joined.Unwrap() {
			if e = withoutCancellation(e); e != nil {
				rest = append(rest, e)
			}
		}
		return errors.Join(rest...)
	}
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
