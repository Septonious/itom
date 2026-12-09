package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestRC36IdleLeaseYieldsToAuthenticatedNegotiation(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	c := NewReclamationCoordinator()
	l := &IMAPLink{ctx: ctx, reclaimer: c}
	other := &IMAPLink{ctx: ctx, reclaimer: c}
	a := &mailAccountState{ctx: ctx, link: other, config: MailAccount{Host: "imap.fixture", Username: "fixture"}}
	c.quietSince = time.Now().Add(-10 * time.Second)
	idle, cancel := context.WithCancel(ctx)
	defer cancel()
	if !c.idleLease(a, cancel) {
		t.Fatal("idle lease rejected before handshake")
	}
	l.trackHandshake(SessionID{1}, true)
	if idle.Err() != context.Canceled {
		t.Fatal("pending authenticated handshake did not cancel idle lease")
	}
	c.endIdle()
	if c.idleLease(a, func() {}) {
		t.Fatal("new idle lease allowed during handshake")
	}
	l.trackHandshake(SessionID{2}, true)
	l.trackHandshake(SessionID{1}, false)
	if c.idleLease(a, func() {}) {
		t.Fatal("one remaining handshake did not prevent idle lease")
	}
	l.trackHandshake(SessionID{2}, false)
	if c.idleLease(a, func() {}) {
		t.Fatal("quiet interval was not restarted")
	}
	c.quietSince = time.Now().Add(-10 * time.Second)
	if !c.idleLease(a, func() {}) {
		t.Fatal("idle lease never resumed")
	}
	c.endIdle()
}

func TestRC36ClosedLinkReleasesReclamationFence(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := NewReclamationCoordinator()
	l := &IMAPLink{ctx: ctx, reclaimer: c}
	other := &IMAPLink{ctx: context.Background(), reclaimer: c}
	a := &mailAccountState{ctx: other.ctx, link: other, config: MailAccount{Host: "imap.fixture", Username: "fixture"}}
	c.sessionStarted(l)
	l.trackHandshake(SessionID{1}, true)
	cancel()
	c.linkClosed(l)
	c.sessionStarted(l)
	l.trackHandshake(SessionID{2}, true)
	if len(c.sessions) != 0 || len(c.pendingHandshakes) != 0 {
		t.Fatal("closed link left a stale global fence")
	}
	c.quietSince = time.Now().Add(-10 * time.Second)
	if !c.idleLease(a, func() {}) {
		t.Fatal("closed link prevented maintenance")
	}
	c.endIdle()
}

func TestRC36MaintenanceRefusesPendingHandshake(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := NewReclamationCoordinator()
	l := &IMAPLink{ctx: ctx, reclaimer: c}
	a := &mailAccountState{ctx: ctx, link: l}
	l.trackHandshake(SessionID{1}, true)
	if _, err := a.maintenanceStep(ctx, nil, true); err != context.Canceled {
		t.Fatalf("maintenance did not reject pending handshake: %v", err)
	}
}
