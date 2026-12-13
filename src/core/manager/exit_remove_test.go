package manager

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitRemovalConfirmation(t *testing.T) {
	for _, input := range []string{"", "yes", "purge", "REMOVE", "PURGE"} {
		u := New(t.TempDir())
		var out bytes.Buffer
		u.Out = &out
		u.In = bufio.NewReader(strings.NewReader(input + "\n"))
		calls := 0
		removed, err := u.confirmExitRemoval(func(purge bool) error {
			calls++
			if purge != (input == "PURGE") {
				t.Fatal("wrong removal type")
			}
			return nil
		})
		if err != nil || removed != (input == "PURGE" || input == "REMOVE") || (calls == 1) != removed {
			t.Fatal(input, removed, calls, err)
		}
	}
}
func TestExitRemovalIsScoped(t *testing.T) {
	for _, mode := range []string{"keep", "purge", "stop", "disable", "daemon-reload", "foreign", "symlink", "custom-state"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			state := filepath.Join(dir, "itom-exit-state")
			if err := os.Mkdir(state, 0700); err != nil {
				t.Fatal(err)
			}
			cfg := filepath.Join(state, "exit.json")
			binary, unit := filepath.Join(dir, "itom-exit"), filepath.Join(dir, exitUnit)
			primary := filepath.Join(dir, "itom.service")
			other := filepath.Join(state, "notes")
			for k, v := range map[string]string{binary: "exit", unit: string(exitUnitContents()), primary: "primary", cfg: "private", other: "keep"} {
				if err := os.WriteFile(k, []byte(v), 0600); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "foreign":
				if err := os.WriteFile(unit, []byte("ExecStart=other"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Remove(binary); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(primary, binary); err != nil {
					t.Fatal(err)
				}
			case "custom-state":
				if _, err := New(state).ConfirmExitRemoval(); err == nil {
					t.Fatal("custom path accepted")
				}
				return
			}
			var calls []string
			err := removeExitFiles(binary, unit, state, mode != "keep", func(args ...string) error {
				calls = append(calls, strings.Join(args, " "))
				if args[0] == mode {
					return errors.New("test failure")
				}
				return nil
			})
			success := mode == "keep" || mode == "purge"
			if (err == nil) != success {
				t.Fatal(err)
			}
			if success && strings.Join(calls, ",") != "stop itom-exit.service,disable itom-exit.service,daemon-reload" {
				t.Fatal(calls)
			}
			if (mode == "foreign" || mode == "symlink") && len(calls) != 0 {
				t.Fatal(calls)
			}
			for _, path := range []string{binary, unit, cfg, primary, other} {
				_, err := os.Lstat(path)
				gone := success && (path == binary || path == unit || path == cfg && mode == "purge")
				if os.IsNotExist(err) != gone {
					t.Fatal(path, err)
				}
			}
			for path, v := range map[string]string{primary: "primary", other: "keep"} {
				if data, err := os.ReadFile(path); err != nil || string(data) != v {
					t.Fatal(path, err)
				}
			}
		})
	}
}
