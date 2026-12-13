package manager

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// ConfirmExitRemoval is shared by the exit menu and the exit-only command.
// A custom --state must never redirect removal to a different installation.
func (u *UI) ConfirmExitRemoval() (bool, error) {
	if filepath.Clean(u.State) != exitState {
		return false, errors.New("use the installed exit manager with its default state directory")
	}
	return u.confirmExitRemoval(func(purge bool) error {
		if runtime.GOOS != "linux" || os.Geteuid() != 0 {
			return errors.New("exit removal requires Linux, sudo and systemd")
		}
		return removeExitFiles(exitBinary, exitUnitFile, exitState, purge, func(args ...string) error { return boundedSystemctl(u.Out, args...) })
	})
}

func (u *UI) confirmExitRemoval(remove func(bool) error) (bool, error) {
	fmt.Fprintln(u.Out, "This stops the exit and disconnects its users. The primary ITOM server is left in place.")
	fmt.Fprintln(u.Out, "Type REMOVE to keep the pairing, or PURGE to delete exit.json and its private key permanently.")
	answer, err := u.ask("Enter anything else to cancel")
	if err != nil {
		return false, err
	}
	if answer != "REMOVE" && answer != "PURGE" {
		fmt.Fprintln(u.Out, "Exit removal cancelled.")
		return false, nil
	}
	purge := answer == "PURGE"
	if err = remove(purge); err != nil {
		return false, err
	}
	if purge {
		fmt.Fprintln(u.Out, "Exit uninstalled. Local exit identity removed. A new installation will need new pairing.")
	}
	if !purge {
		fmt.Fprintln(u.Out, "Exit uninstalled. Existing pairing preserved in /var/lib/itom-exit.")
	}
	return true, nil
}

func removeExitFiles(binary, unit, state string, purge bool, run func(...string) error) error {
	info, err := os.Lstat(unit)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular ITOM exit service file")
	}
	body, err := os.ReadFile(unit)
	if err != nil {
		return err
	}
	if !bytes.Equal(body, exitUnitContents()) {
		return errors.New("exit service differs from the installed unit, removal cancelled")
	}
	if err = checkExitFile(binary); err != nil {
		return err
	}
	config := filepath.Join(state, "exit.json")
	if purge {
		s, e := os.Lstat(state)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if e == nil && !s.IsDir() {
			return errors.New("expected a regular exit state directory")
		}
		if err = checkExitFile(config); err != nil {
			return err
		}
	}
	for _, action := range []string{"stop", "disable"} {
		if err = run(action, exitUnit); err != nil {
			return fmt.Errorf("%s exit: %w", action, err)
		}
	}
	if err = os.Remove(unit); err != nil {
		return err
	}
	if err = run("daemon-reload"); err != nil {
		return errors.Join(err, atomicFile(unit, body, 0644))
	}
	if err = os.Remove(binary); err != nil && !os.IsNotExist(err) {
		return errors.Join(err, atomicFile(unit, body, 0644), run("daemon-reload"))
	}
	if purge {
		if err = os.Remove(config); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("exit uninstalled but identity removal failed: %w", err)
		}
		// Only remove an empty directory. Leave unrelated state untouched.
		if entries, e := os.ReadDir(state); e == nil && len(entries) == 0 {
			_ = os.Remove(state)
		}
	}
	return nil
}

func checkExitFile(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to remove non-regular file %s", path)
	}
	return nil
}
