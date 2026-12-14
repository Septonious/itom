package mailstream

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

type retirementFixture struct {
	imapserver.Session
	mode         string
	calls        *atomic.Int32
	beforeDelete func()
}

func (s *retirementFixture) Delete(name string) error {
	if s.calls.Add(1) == 1 {
		switch s.mode {
		case "false_success":
			return nil
		case "lost_result":
			if err := s.Session.Delete(name); err != nil {
				return err
			}
			return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "result unknown"}
		}
	}
	return s.Session.Delete(name)
}
func (s *retirementFixture) Status(name string, opts *imap.StatusOptions) (*imap.StatusData, error) {
	status, err := s.Session.Status(name, opts)
	if err == nil && opts.NumMessages && opts.UIDValidity && !bootstrapControlFolder(name) && s.beforeDelete != nil {
		s.beforeDelete()
	}
	return status, err
}

func retirementAccount(t *testing.T, wrap func(imapserver.Session) imapserver.Session) (*mailAccountState, *mailPipe) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	accounts, _ := applicationMailServerWrapped(t, true, false, wrap)
	p, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.close)
	l := &IMAPLink{ctx: ctx, identity: "ended-session", reclaimer: NewReclamationCoordinator()}
	a := &mailAccountState{ctx: ctx, link: l, config: accounts[0]}
	l.accounts = []*mailAccountState{a}
	l.reclaimer.quietSince = time.Now().Add(-time.Minute)
	seedNamespace(t, p, l.identity)
	for _, out := range []bool{false, true} {
		seedCollectionFolder(t, p, l.controlFolder(out), 0)
	}
	return a, p
}

func TestSessionRetirementAuditsUnknownOutcomes(t *testing.T) {
	for _, mode := range []string{"false_success", "lost_result"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			a, p := retirementAccount(t, func(s imapserver.Session) imapserver.Session {
				return &retirementFixture{Session: s, mode: mode, calls: &calls}
			})
			l, c := a.link, a.link.reclaimer
			id := SessionID{9}
			if err := l.reserveFolderSession(id); err != nil {
				t.Fatal(err)
			}
			folder := l.segmentFolder(id, true, 0)
			seedCollectionFolder(t, p, folder, 3)
			l.idleMaintenance(a)
			if !c.snapshot().Paused || calls.Load() != 1 || a.maintenance.deletedFolders != 0 {
				t.Fatal("unconfirmed deletion passed audit", c.snapshot())
			}
			l.idleMaintenance(a)
			if calls.Load() != 1 {
				t.Fatal("quarantine bypassed")
			}
			c.mu.Lock()
			c.failureLocked(a).retryAt = time.Now().Add(-time.Second)
			c.mu.Unlock()
			l.idleMaintenance(a)
			rows, err := p.client.List("", folder, nil).Collect()
			expected := int32(2)
			if mode == "lost_result" {
				expected = 1
			}
			if err != nil || len(rows) != 0 || calls.Load() != expected || c.snapshot().Paused {
				t.Fatal("idle audit did not reconcile", err, calls.Load(), c.snapshot())
			}
		})
	}
}

func TestSessionRetirementYieldsDuringFinalAudit(t *testing.T) {
	var calls atomic.Int32
	var owner atomic.Pointer[IMAPLink]
	a, p := retirementAccount(t, func(s imapserver.Session) imapserver.Session {
		return &retirementFixture{Session: s, calls: &calls, beforeDelete: func() {
			if l := owner.Swap(nil); l != nil {
				l.trackHandshake(SessionID{2}, true)
			}
		}}
	})
	l := a.link
	id := SessionID{1}
	if err := l.reserveFolderSession(id); err != nil {
		t.Fatal(err)
	}
	folder := l.parkingFolder(id, true)
	seedCollectionFolder(t, p, folder, 0)
	owner.Store(l)
	l.idleMaintenance(a)
	if owner.Load() != nil || calls.Load() != 0 || l.reclaimer.snapshot().Paused {
		t.Fatal("handshake did not interrupt final audit")
	}
	l.trackHandshake(SessionID{2}, false)
	l.reclaimer.mu.Lock()
	l.reclaimer.quietSince = time.Now().Add(-time.Minute)
	l.reclaimer.mu.Unlock()
	l.idleMaintenance(a)
	if calls.Load() != 1 {
		t.Fatal("cleanup failed to resume", l.reclaimer.snapshot())
	}
}

func TestSessionRetirementProvesAllNamesAfterRestart(t *testing.T) {
	a, p := retirementAccount(t, func(s imapserver.Session) imapserver.Session { return s })
	l := a.link
	// No in-memory alias bindings survive restart. Recover from the exact SU
	// proof. Also leave an unbound lookalike and a protected mailbox in scope.
	for i := 1; i <= 4; i++ {
		id := SessionID{byte(i)}
		if err := l.bindSessionNamespace(l.ctx, p, id); err != nil {
			t.Fatal(err)
		}
		for _, out := range []bool{true, false} {
			seedCollectionFolder(t, p, l.parkingFolder(id, out), 0)
			seedCollectionFolder(t, p, l.segmentFolder(id, out, 0), 2)
			seedCollectionFolder(t, p, l.segmentFolder(id, out, 1), 0)
		}
	}
	unknown := l.segmentFolder(SessionID{7}, true, 0)
	seedCollectionFolder(t, p, unknown, 1)
	for turn := 0; turn < 8 && a.maintenance.lastIdle.IsZero(); turn++ {
		l.idleMaintenance(a)
	}
	if a.maintenance.deletedFolders != 28 || a.maintenance.unverifiedFolders != 1 || a.maintenance.remainingFolders != 1 || a.maintenance.emptiedFolders != 28 || a.maintenance.lastIdle.IsZero() {
		t.Fatal("retained verified session names", a.maintenance.deletedFolders, l.reclaimer.snapshot())
	}
	rows, err := p.client.List("", l.folderPrefix()+"-*", nil).Collect()
	if err != nil || len(rows) != 3 {
		t.Fatal("persistent scope changed", err, len(rows))
	}
	for _, name := range []string{unknown, l.ownerFolder()} {
		box, err := p.client.Select(name, nil).Wait()
		if err != nil || box.NumMessages != 1 {
			t.Fatal("unproved mailbox or owner mutated", err)
		}
	}
}
