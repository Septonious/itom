package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"itom.local/core/manager"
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
	switch command {
	case "field-init", "serve", "version", "egress-test", "diagnostics", "export-diagnostics", "traffic", "exit":
	default:
		return errors.New("RC5_FIELD_ONLY: use field-init, serve, traffic, diagnostics, export-diagnostics, egress-test or exit; production install/menu/purge disabled")
	}
	exitOnly := filepath.Base(os.Args[0]) == "itom-exit"
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	defaultState := fieldState
	if exitOnly && command == "exit" {
		defaultState = "/var/lib/itom-exit"
	}
	state := flags.String("state", defaultState, "private state directory")
	profile := flags.String("profile", "", "private pool JSON or source server.db (read-only)")
	mode := flags.String("mode", "", "server diagnostics: on or off; restart service to apply")
	uid := flags.String("uid", "", "client UID for traffic or message (default: all clients)")
	watch := flags.Bool("watch", false, "refresh traffic every second until Ctrl+C")
	exitConfig := flags.String("config", "", "private exit or egress JSON file")
	direct := flags.Bool("direct", false, "explicit direct egress for isolated field testing")
	isolated := flags.Bool("confirm-isolated-pool", false, "confirm exclusive test pool, no live other ITOM clients or server")
	target := flags.String("target", "example.com:443", "authenticated egress probe destination")
	if e := flags.Parse(args); e != nil {
		return e
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if command != "exit" && command != "field-init" {
		if _, err := fieldValidateState(*state); err != nil {
			return err
		}
	}
	switch command {
	case "field-init":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		return fieldInit(ctx, *state, *profile, *exitConfig, *direct, *isolated)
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
		ln, e := net.Listen("tcp", c.Listen)
		if e != nil {
			return e
		}
		log.Print("event=encrypted_exit_listening protocol=" + relay.Protocol + " address=" + ln.Addr().String())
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
		conn, e := d.Connect(ctx, *target)
		if e != nil {
			return e
		}
		defer conn.Close()
		fmt.Println("Authenticated encrypted exit TCP connection succeeded (no direct fallback). Protocol: " + relay.Protocol)
		return nil
	case "traffic":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
		defer stop()
		return manager.ShowTraffic(ctx, *state, *uid, *watch, os.Stdout)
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
	case "export-diagnostics":
		path := filepath.Join("/tmp", "ITOM_RC5_Field1_server_"+time.Now().UTC().Format("20060102T150405.000000000Z")+".zip")
		if e := manager.ExportDiagnostics(*state, path); e != nil {
			return e
		}
		fmt.Println("Diagnostics archive:", path)
		return nil
	case "serve":
		cfg, e := fieldValidateState(*state)
		if e != nil {
			return e
		}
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
		upstream, e := relay.OpenRoutesWithLog(filepath.Join(*state, "egress.json"), logger)
		if e != nil {
			return e
		}
		e = tunnel.ServeManagedWithRoute(ctx, cfg, filepath.Join(*state, "tunnel-server"), logger, nil, upstream)
		if ctx.Err() != nil {
			if verifyErr := manager.VerifyCapacityState(*state); verifyErr != nil {
				return errors.Join(e, verifyErr)
			}
		}
		if errors.Is(e, context.Canceled) {
			return nil
		}
		return e

	default:
		return errors.New("RC5_FIELD_ONLY")
	}
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "ITOM:", e)
		os.Exit(1)
	}
}
