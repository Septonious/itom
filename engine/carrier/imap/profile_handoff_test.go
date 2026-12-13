package imap

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// A selected publication reaches the independent reader while the sender
// still owns the command. This is an in-process fault, not a wire protocol.
type pauseTag struct {
	armed            atomic.Bool
	visible, release chan struct{}
	ctx              context.Context
}

type handoffStore struct {
	imapserver.Session
	gate *pauseTag
}

func (s handoffStore) Append(name string, r protocol.LiteralReader, opts *protocol.AppendOptions) (*protocol.AppendData, error) {
	ref, err := s.Session.Append(name, r, opts)
	if err == nil && s.gate.armed.CompareAndSwap(true, false) {
		close(s.gate.visible)
		select {
		case <-s.gate.release:
		case <-s.gate.ctx.Done():
			return nil, s.gate.ctx.Err()
		}
	}
	return ref, err
}

type grantFixture struct {
	lease     *session.AccountLease
	owner     conductor.AccountOwner
	flight    *conductor.Flight
	conn      [conductor.RolesPerAccount]*Mailbox
	writer    *conductor.Writer
	cursor    Reference
	ledger    *retention.Ledger
	slot      retention.Slot
	path      int
	direction estimate.Direction
}

func (g *grantFixture) close() {
	g.lease.Stop()
	for i, m := range g.conn {
		if m != nil {
			_ = m.Close()
			g.conn[i] = nil
		}
	}
	g.lease.Release()
}

// Exercise control and data roles with ordinary fixture messages. No
// provider account or wire-level handshake is involved. The two isolated
// folders are pre-created by the fixture before either user connects.
func startGrant(t *testing.T, p *conductor.Profile, f *conductor.Flight, s *session.Lifecycle, cfg TLSConfig, device, path int, clock time.Time) *grantFixture {
	t.Helper()
	g := reserveGrant(t, p, f, s, device, path)
	if err := g.openFixture(cfg, 1); err != nil {
		t.Fatal(err)
	}
	g.verifyGrant(t, p, s, device, clock)
	return g
}

func reserveGrant(t *testing.T, p *conductor.Profile, f *conductor.Flight, s *session.Lifecycle, device, path int) *grantFixture {
	t.Helper()
	owner, err := p.Reserve(p.Revision(), device, path)
	if err != nil {
		t.Fatal("reserve", err)
	}
	return leaseGrant(t, owner, f, s, path)
}

func leaseGrant(t *testing.T, owner conductor.AccountOwner, f *conductor.Flight, s *session.Lifecycle, path int) *grantFixture {
	t.Helper()
	var err error
	g := &grantFixture{owner: owner, flight: f, path: path}
	account := fmt.Sprint(path)
	g.lease, err = s.AcquireAccount(1, account)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.close)
	return g
}

// The owning scheduler observes g only after the worker reports completion.
func (g *grantFixture) openFixture(cfg TLSConfig, parallel int) error {
	return g.lease.StartRoles(parallel, func(ctx context.Context, role session.Role) error {
		m, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
		if err != nil {
			return err
		}
		g.conn[role] = m
		return nil
	})
}

func (g *grantFixture) verifyGrant(t *testing.T, p *conductor.Profile, s *session.Lifecycle, device int, clock time.Time) {
	t.Helper()
	f, owner, path := g.flight, g.owner, g.path
	ctx, account := g.lease.Context(), fmt.Sprint(path)
	folder := []string{"fixture-retention", "fixture-second"}[device]
	inv, err := g.conn[session.ControlReader].Inspect(ctx, folder)
	if err != nil || inv.Messages != 0 {
		t.Fatal("initial inventory", err)
	}
	g.slot = retention.Slot{Folder: inv.Mailbox, Validity: inv.Validity, Session: fmt.Sprintf("device-%d", device), Direction: [2]string{"up", "down"}[g.direction], Generation: 1}
	g.ledger, err = retention.New(account, retention.Limits{Bytes: 1 << 20, Records: 128, Slots: 1}, func(retention.Snapshot) error { return nil })
	if err == nil {
		err = g.ledger.Open(g.slot)
	}
	if err != nil {
		t.Fatal("open", err)
	}
	g.cursor = Reference{Mailbox: inv.Mailbox, Validity: inv.Validity}
	g.writer, err = f.BindAccountWriter(owner, g.direction, time.Since(clock))
	if err != nil {
		t.Fatal(err)
	}
	body := fixtureText(100+device*10+path, 1024)
	id, err := g.ledger.Reserve(g.slot, uint64(len(body)), false)
	if err != nil {
		t.Fatal(err)
	}
	tag, err := g.conn[session.ControlWriter].Append(ctx, inv.Mailbox, body)
	if err != nil || g.ledger.Confirm(g.slot, id, uint32(tag.UID)) != nil {
		t.Fatal("setup publication", err)
	}
	g.verify(t, session.ControlReader, id, body)
	if tag != g.cursor || !s.CurrentAccount(g.lease) || p.Verified(owner) != nil || g.writer.SetReady(true, time.Since(clock)) != nil {
		t.Fatal("unverified startup")
	}
}

func (g *grantFixture) verify(t *testing.T, role session.Role, id uint64, expected []byte) {
	t.Helper()
	next, body, err := g.conn[role].ReadNext(g.lease.Context(), g.cursor)
	if err != nil || !bytes.Equal(body, expected) || next.UID <= g.cursor.UID ||
		next.Validity != g.cursor.Validity || next.Mailbox != g.cursor.Mailbox ||
		g.ledger.Receive(g.slot, id, uint32(next.UID)) != nil {
		t.Fatal("independent delivery", err)
	}
	g.cursor = next
}

func (g *grantFixture) transfer(t *testing.T, clock time.Time, index int, hook func() func()) {
	t.Helper()
	body := fixtureText(index, 1024)
	ticket, retry, err := g.flight.BeginAvailable(1, estimate.Upload, g.path, 1024, time.Since(clock))
	if err == conductor.ErrBusy && retry > 0 {
		select {
		case <-time.After(time.Until(clock.Add(retry))):
		case <-g.lease.Context().Done():
			t.Fatal("pacing deadline")
		}
		ticket, _, err = g.flight.BeginAvailable(1, estimate.Upload, g.path, 1024, time.Since(clock))
	}
	if err != nil || ticket.Path() != g.path {
		t.Fatal("data grant", err)
	}
	id, err := g.ledger.Reserve(g.slot, uint64(len(body)), false)
	if err != nil {
		t.Fatal("retention", err)
	}
	ctx := g.lease.Context()
	var tag Reference
	var appendErr error
	var wg sync.WaitGroup
	defer func() {
		if t.Failed() {
			g.lease.Stop()
		}
		wg.Wait()
	}()
	wg.Go(func() { tag, appendErr = g.conn[session.DataWriter].Append(ctx, g.slot.Folder, body) })
	var release func()
	if hook != nil {
		release = hook()
	} else {
		wg.Wait()
	}
	g.verify(t, session.DataReader, id, body)
	if err := g.flight.Finish(ticket, time.Since(clock), estimate.Measured); err != nil {
		t.Fatal(err)
	}
	if release != nil {
		release()
	}
	wg.Wait()
	if appendErr != nil || tag != g.cursor || g.ledger.Confirm(g.slot, id, uint32(tag.UID)) != nil ||
		g.flight.WriterDone(ticket, true, time.Since(clock)) != nil {
		t.Fatal("tag or settlement", appendErr)
	}
}

func TestProfileMailboxHandoff(t *testing.T) {
	if testing.Short() {
		t.Skip("loopback TLS handoff")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	clock := time.Now()
	gate := &pauseTag{visible: make(chan struct{}), release: make(chan struct{}), ctx: ctx}
	var cfg [3]TLSConfig
	for i := range cfg {
		var wrap func(imapserver.Session) imapserver.Session
		if i == 1 {
			wrap = func(s imapserver.Session) imapserver.Session { return handoffStore{s, gate} }
		}
		cfg[i], _ = tlsFixtureWithCaps(t, wrap, protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}}, "fixture-second")
		cfg[i].Timeout = 5 * time.Second
	}
	b := conductor.ProfileBudget{Count: 3, Sockets: 12}
	for i := range cfg {
		b.PerAccount[i] = 4
	}
	p, err := conductor.NewProfile(b)
	if err != nil {
		t.Fatal(err)
	}
	d := conductor.ProfileDemand{{Generation: 1, Target: 2, Allowed: 3}, {Generation: 1, User: 1, Target: 1, Allowed: 6}}
	if err := p.Reconcile(p.Revision(), d, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	var sessions [2]*session.Lifecycle
	var flights [2]*conductor.Flight
	for i := range sessions {
		sessions[i], err = session.NewLifecycle(ctx, []string{"0", "1", "2"})
		if err != nil {
			t.Fatal(err)
		}
		flights[i], err = p.Attach(p.Revision(), i, 0, conductor.Config{Accounts: 3, Unit: 1024, Ceiling: 16 * 1024, Target: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
	}
	left := startGrant(t, p, flights[0], sessions[0], cfg[0], 0, 0, clock)
	moving := startGrant(t, p, flights[0], sessions[0], cfg[1], 0, 1, clock)
	right := startGrant(t, p, flights[1], sessions[1], cfg[2], 1, 2, clock)
	check := func(want int) {
		t.Helper()
		if p.Snapshot().Sockets != want || sessions[0].Status().Owners+sessions[1].Status().Owners != want {
			t.Fatal("lease and budget diverged")
		}
	}
	check(12)
	gate.armed.Store(true)
	moving.transfer(t, clock, 1, func() func() {
		select {
		case <-gate.visible:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		d[0].Target, d[1].Target = 1, 2
		if err := p.Reconcile(p.Revision(), d, conductor.Assignments{}); err != nil {
			t.Fatal(err)
		}
		v := p.Snapshot()
		if v.Plan.Granted(1) != 6 || v.Usable[0] != 1 || v.Usable[1] != 4 || v.Draining[0] != 2 {
			t.Fatal("partial handoff")
		}
		if _, err := p.Reserve(p.Revision(), 1, 1); err != conductor.ErrBusy {
			t.Fatal("overlap")
		}
		if p.Joined(moving.owner) != conductor.ErrBusy {
			t.Fatal("premature release")
		}
		left.transfer(t, clock, 2, nil)
		right.transfer(t, clock, 3, nil)
		check(12)
		return func() {
			if p.Joined(moving.owner) != conductor.ErrBusy {
				t.Fatal("receipt released live command")
			}
			close(gate.release)
		}
	})
	moving.close()
	if p.Joined(moving.owner) != nil {
		t.Fatal("old owner stuck")
	}
	check(8)
	replacement := startGrant(t, p, flights[1], sessions[1], cfg[1], 1, 1, clock)
	if p.Failed(moving.owner) != conductor.ErrRevision || p.Retiring(replacement.owner) {
		t.Fatal("stale failure")
	}
	check(12)
	replacement.transfer(t, clock, 4, nil)
	left.transfer(t, clock, 5, nil)
	right.transfer(t, clock, 6, nil)
	if err := p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}); err != nil {
		t.Fatal(err)
	}
	for _, g := range []*grantFixture{left, right, replacement} {
		g.close()
		if p.Joined(g.owner) != nil {
			t.Fatal("shutdown")
		}
	}
	check(0)
	for i, s := range sessions {
		if s.Close(ctx) != nil || p.Detach(p.Revision(), flights[i]) != nil {
			t.Fatal("leaked device")
		}
	}
}
