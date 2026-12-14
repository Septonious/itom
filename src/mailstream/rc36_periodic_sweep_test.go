package mailstream

import (
	"context"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
)

// Exercise real loopback IMAP commands through two complete idle inventories.
// Force the already-completed sweep's timestamp to expire instead of sleeping
// for 30 seconds; each subsequent turn uses the ordinary maintenance owner.
func TestRC36PeriodicIdleSweepMakesProgress(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	probe, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer probe.close()
	l := &IMAPLink{ctx: ctx, identity: "periodic-idle-sweep", reclaimer: NewReclamationCoordinator()}
	a := &mailAccountState{ctx: ctx, link: l, config: accounts[0]}
	l.accounts = []*mailAccountState{a}
	l.reclaimer.quietSince = time.Now().Add(-10 * time.Second)
	seedNamespace(t, probe, l.identity)
	create := func(folder string, message bool) {
		t.Helper()
		if err := probe.client.Create(folder, nil).Wait(); err != nil {
			t.Fatal(err)
		}
		if message {
			cmd, err := probe.startAppend(folder, []byte("Subject: fixture\r\n\r\nretained"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = cmd.Wait(); err != nil {
				t.Fatal(err)
			}
		}
	}
	count := func(folder string) uint32 {
		t.Helper()
		s, err := probe.client.Status(folder, &imap.StatusOptions{NumMessages: true}).Wait()
		if err != nil || s == nil || s.NumMessages == nil {
			t.Fatalf("cannot verify folder %q: %v", folder, err)
		}
		return *s.NumMessages
	}
	for _, folder := range []string{l.controlFolder(true), l.controlFolder(false)} {
		create(folder, false)
	}
	create("unrelated-personal", true)
	old1 := l.segmentFolder(SessionID{1}, true, 0)
	if err := l.reserveFolderSession(SessionID{1}); err != nil {
		t.Fatal(err)
	}
	create(old1, true)
	sweep := func() {
		t.Helper()
		for turn := 0; turn < 12; turn++ {
			l.idleMaintenance(a)
			if snap := l.reclaimer.snapshot(); snap.Paused {
				t.Fatalf("unexpected quarantine: %+v", snap)
			}
			if !a.maintenance.lastIdle.IsZero() && time.Since(a.maintenance.lastIdle) < time.Second {
				return
			}
		}
		t.Fatal("idle inventory never completed; cursor reset or starved")
	}
	sweep()
	if rows, err := probe.client.List("", old1, nil).Collect(); err != nil || len(rows) != 0 {
		t.Fatal("proved session folder was not removed", err)
	}
	old2 := l.segmentFolder(SessionID{2}, false, 0)
	if err := l.reserveFolderSession(SessionID{2}); err != nil {
		t.Fatal(err)
	}
	create(old2, true)
	a.maintenance.lastIdle = time.Now().Add(-31 * time.Second)
	sweep()
	if rows, err := probe.client.List("", old2, nil).Collect(); err != nil || len(rows) != 0 {
		t.Fatal("proved session folder was not removed", err)
	}
	if count("unrelated-personal") != 1 || count(l.ownerFolder()) != 1 {
		t.Fatal("idle sweep touched unrelated mail or namespace proof")
	}
}
