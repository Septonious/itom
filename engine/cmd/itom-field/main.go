// Command itom-field runs one IMAP calibration as the Linux endpoint.
// It never listens on a network port. No account data goes in argv.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"itom.local/engine/field"
	"itom.local/engine/internal/strictjson"
)

var errInput = errors.New("use a private regular JSON file containing user and password")

func load(path string) (field.Config, error) {
	var in struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return field.Config{}, errInput
	}
	f, err := os.Open(path)
	if err != nil {
		return field.Config{}, errInput
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || opened.Mode().Perm()&0077 != 0 ||
		strictjson.Decode(f, 4096, &in) != nil || in.User == "" || in.Password == "" {
		return field.Config{}, errInput
	}
	return field.Config{User: in.User, Password: in.Password}, nil
}

func main() { os.Exit(execute()) }

func execute() int {
	path := flag.String("config", "", "path to private account JSON")
	dir := flag.String("state", "", "existing private field state directory (0700)")
	first := flag.Bool("provision", false, "create this endpoint's ledger exclusively, first run only")
	version := flag.Bool("version", false, "print build revision and exit")
	flag.Parse()
	if *version {
		fmt.Println(field.Revision)
		return 0
	}
	cfg, err := load(*path)
	if err != nil || *dir == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, errInput, "and -state DIRECTORY")
		return 2
	}
	cfg.Directory, cfg.Provision = *dir, *first
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pathCode := filepath.Join(*dir, "pairing-code")
	// Never overwrite or remove a file left by another run.
	f, err := os.OpenFile(pathCode, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot reserve private pairing-code file")
		return 2
	}
	defer func() {
		own, e := f.Stat()
		f.Close()
		if current, statErr := os.Lstat(pathCode); e == nil && statErr == nil && os.SameFile(own, current) {
			os.Remove(pathCode)
		}
	}()
	report := field.Peer(ctx, cfg, func(code string) error {
		if _, err := fmt.Fprintln(f, code); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Ready. Read pairing-code in your private state directory. Start the phone within two minutes.")
		return nil
	})
	fmt.Println(report.Text())
	if report.Status != "complete" {
		return 1
	}
	return 0
}
