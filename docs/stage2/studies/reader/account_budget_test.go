package imap

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// One scheduler and one durable account ledger for two local TLS endpoints.
// Each endpoint owns its own four physical roles. The test directly observes
// both endpoints and never treats its local callbacks as remote proof.
type sharedBudgetRun struct {
	endpoints [2]*session.Lifecycle
	devices   [2]jointDevice
	path      feedbackPath
	config    TLSConfig
	store     *retention.DiskStore
	limits    retention.Limits
	file      string
	slots     [4]retention.Slot
	literal   uint64
}

func (r *sharedBudgetRun) reopen(t *testing.T) {
	t.Helper()
	before := r.store.Ledger().Snapshot()
	assertProcessOK(t, r.store.Close())
	db, err := retention.OpenDiskStore(r.file, processAccount, r.limits, false, time.Second)
	assertProcessOK(t, err)
	r.store = db
	if !reflect.DeepEqual(db.Ledger().Snapshot(), before) {
		t.Fatal("shared debt changed on reopen")
	}
}

func (r *sharedBudgetRun) inventory(t *testing.T, m *Mailbox, round int) {
	t.Helper()
	l := r.store.Ledger()
	var bytes uint64
	for i, slot := range r.slots[:(round+1)*2] {
		audit, err := m.ReviewRetention(t.Context(), l, processAccount, slot)
		assertProcessOK(t, err)
		expected := retention.Review{Both: retention.Charge{Records: 18, Bytes: 18 * r.literal}, Visible: 18}
		if i%2 == 0 {
			expected = retention.Review{Both: retention.Charge{Records: 1, Bytes: r.literal}, Received: retention.Charge{Records: 1, Bytes: r.literal}, Visible: 2}
		}
		if audit != expected {
			t.Fatal("wrong account evidence", i, audit)
		}
		bytes += audit.Both.Bytes + audit.Received.Bytes
		if _, err := l.Eligible(slot); !errors.Is(err, retention.ErrEvidence) {
			t.Fatal("premature release", err)
		}
	}
	if bytes != uint64(round+1)*20*r.literal {
		t.Fatal("aggregate charge", bytes)
	}
}

func (r *sharedBudgetRun) generation(t *testing.T, n int, owner conductor.AccountOwner, roles [2]*grantFixture) *grantFixture {
	t.Helper()
	i := n % 2
	writer, reader := roles[i], roles[1-i]
	j := &r.devices[i]
	folder := []string{"fixture-retention", "fixture-reverse", "fixture-up-2", "fixture-down-2"}[n]
	ctx := writer.lease.Context()
	inv, err := reader.conn[session.ControlReader].Inspect(ctx, folder)
	assertProcessOK(t, err)
	if inv.Messages != 0 || inv.Validity == 0 || inv.Mailbox != folder {
		t.Fatal("invalid generation")
	}
	slot := retention.Slot{Folder: folder, Validity: inv.Validity, Session: "fixture", Generation: uint64(n + 1), Direction: [2]string{"up", "down"}[i]}
	r.slots[n] = slot
	g := &grantFixture{owner: owner, lease: writer.lease, flight: j.flight, direction: j.direction, ledger: r.store.Ledger(), slot: slot, cursor: Reference{Mailbox: folder, Validity: inv.Validity}}
	// Borrow each real connection once. The endpoint leases own their closes.
	g.conn[session.DataWriter] = writer.conn[session.DataWriter]
	g.conn[session.DataReader] = reader.conn[session.DataReader]
	g.conn[session.ControlWriter] = writer.conn[session.ControlWriter]
	g.conn[session.ControlReader] = reader.conn[session.ControlReader]
	g.writer, err = j.flight.BindAccountWriter(owner, j.direction, time.Since(j.clock))
	assertProcessOK(t, err)
	if g.writer.SetReady(true, time.Since(j.clock)) != conductor.ErrWriter {
		t.Fatal("unverified writer admitted")
	}
	assertProcessOK(t, g.ledger.Open(slot))
	msg := fixtureText(200+n, feedbackUnit)
	id, err := g.ledger.Reserve(slot, uint64(len(msg)), false)
	assertProcessOK(t, err)
	tag, err := g.conn[session.ControlWriter].Append(ctx, folder, msg)
	assertProcessOK(t, err)
	g.verify(t, session.ControlReader, id, msg)
	if g.cursor != tag {
		t.Fatal("wrong setup confirmation")
	}
	assertProcessOK(t, g.ledger.Confirm(slot, id, uint32(tag.UID)))
	return g
}

func (r *sharedBudgetRun) cycle(t *testing.T, round int, early bool, prior conductor.AccountOwner) conductor.AccountOwner {
	t.Helper()
	up, down := &r.devices[0], &r.devices[1]
	p, f := up.profile, up.flight
	h, err := p.Reserve(p.Revision(), 0, 0)
	assertProcessOK(t, err)
	var roles, views [2]*grantFixture
	for i, life := range r.endpoints {
		roles[i] = leaseGrant(t, h, f, life, 0)
		assertProcessOK(t, roles[i].openFixture(r.config, 1))
	}
	for i := range views {
		views[i] = r.generation(t, round*2+i, h, roles)
	}
	assertProcessOK(t, p.Verified(h))
	for _, g := range views {
		assertProcessOK(t, g.writer.SetReady(true, time.Since(up.clock)))
	}
	charge := func() {
		t.Helper()
		if p.Snapshot().Sockets != 4 || p.Snapshot().PerAccount[0] != 4 || r.endpoints[0].Status().Owners != 4 || r.endpoints[1].Status().Owners != 4 {
			t.Fatal("endpoint lease count")
		}
	}
	charge()
	if round > 0 {
		before := p.Snapshot()
		if p.Failed(prior) != conductor.ErrRevision || p.Joined(prior) != conductor.ErrRevision || p.Snapshot() != before {
			t.Fatal("stale callbacks changed the replacement")
		}
	}
	if p.BeginMaintenance(p.Revision(), h) != conductor.ErrBusy {
		t.Fatal("maintenance with no spare")
	}
	r.path.grant = views[0]
	pending := up.begin(t, &r.path)
	if early {
		up.read(t, pending)
		up.consume(t, pending)
	}
	r.path.grant = views[1]
	var final *feedbackWrite
	for i := range 17 {
		w := down.begin(t, &r.path)
		down.read(t, w)
		down.consume(t, w)
		if i == 16 {
			final = w
			break
		}
		down.respond(t, w, false)
	}
	if !early {
		up.read(t, pending)
		up.consume(t, pending)
	}
	up.respond(t, pending, true)
	charge()
	// Both receipts are verified, but the last reverse command is outstanding.
	if p.DrainReady(h) || p.Joined(h) != conductor.ErrBusy || p.Snapshot().Failed[0] != 1 || p.Snapshot().Usable[0] != 0 {
		t.Fatal("drained before reverse command")
	}
	if _, err := p.Reserve(p.Revision(), 0, 0); err != conductor.ErrBusy {
		t.Fatal("replaced before join", err)
	}
	for _, d := range []estimate.Direction{estimate.Upload, estimate.Download} {
		if _, _, err := f.BeginAvailable(1, d, 0, feedbackUnit, time.Since(up.clock)); err != conductor.ErrBusy {
			t.Fatal("admission after loss", err)
		}
	}
	down.respond(t, final, false)
	if !p.DrainReady(h) {
		t.Fatal("settled command still held")
	}
	charge()
	r.inventory(t, roles[0].conn[session.ControlReader], round)
	// Each writer uses its opposite endpoint's reader. Join both sets
	// before closing either endpoint.
	for i := range r.devices {
		r.devices[i].workers.Wait()
	}
	for i, g := range roles {
		g.close()
		if r.endpoints[i].Status().Owners != 0 {
			t.Fatal("leaked endpoint")
		}
	}
	assertProcessOK(t, p.Joined(h))
	if p.Snapshot().Sockets != 0 || p.Joined(h) != conductor.ErrRevision {
		t.Fatal("stale release")
	}
	r.reopen(t)
	return h
}

func TestSharedAccountDebt(t *testing.T) {
	for _, mode := range []string{"early", "late"} {
		t.Run(mode, func(t *testing.T) { exerciseSharedBudget(t, mode) })
	}
}

func exerciseSharedBudget(t *testing.T, mode string) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	var r sharedBudgetRun
	defer func() {
		cancel()
		r.close(t)
	}()
	demand := r.start(t, ctx)
	up, down := &r.devices[0], &r.devices[1]
	p := up.profile
	old := r.cycle(t, 0, mode == "early", conductor.AccountOwner{})
	if _, err := p.Reserve(p.Revision(), 0, 0); err != conductor.ErrBusy {
		t.Fatal("unapproved retry", err)
	}
	assertProcessOK(t, p.Reconcile(p.Revision(), demand, conductor.Assignments{1}))
	r.cycle(t, 1, mode == "late", old)
	if p.Failed(old) != conductor.ErrRevision || r.path.commits.Load() != 40 {
		t.Fatal("stale owner or publication count")
	}
	r.checkDebt(t)
	assertProcessOK(t, p.Detach(p.Revision(), up.flight))
	for _, life := range r.endpoints {
		assertProcessOK(t, life.Close(ctx))
	}
	up.report(t, 2)
	down.report(t, 34)
	for i := range r.devices {
		var samples []int64
		for k, d := range r.devices[i].verified {
			if d != r.devices[i].ordered[k] {
				t.Fatal("unexpected arrival reordering")
			}
			samples = append(samples, d.Nanoseconds())
		}
		t.Logf("VERIFIED order=%s dir=%d ns=%v", mode, i, samples)
	}
	t.Logf("DEBT order=%s records=%d data=%d reserve=%d failed_tags=2 endpoint_roles=4+4 remaining_roles=0", mode, r.path.commits.Load(), 40*r.literal, r.literal)
}

func (r *sharedBudgetRun) close(t *testing.T) {
	for i := range r.devices {
		r.devices[i].workers.Wait()
	}
	if r.store != nil {
		assertProcessOK(t, r.store.Close())
	}
}

func (r *sharedBudgetRun) start(t *testing.T, ctx context.Context) conductor.ProfileDemand {
	t.Helper()
	r.config, _ = tlsFixtureWithCaps(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &r.path.commits, func() bool {
			w := r.path.armed.Swap(nil)
			if w == nil {
				return false
			}
			close(w.visible)
			select {
			case hide := <-w.respond:
				return hide
			case <-ctx.Done():
				return true
			}
		}}
	}, protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}}, "fixture-reverse", "fixture-up-2", "fixture-down-2")
	r.config.Timeout = 4 * time.Second
	b := conductor.ProfileBudget{Count: 1, Sockets: 4}
	b.PerAccount[0] = 4
	p, err := conductor.NewProfile(b)
	assertProcessOK(t, err)
	demand := conductor.ProfileDemand{{Generation: 1, Target: 1, Allowed: 1}}
	assertProcessOK(t, p.Reconcile(p.Revision(), demand, conductor.Assignments{}))
	up, down := &r.devices[0], &r.devices[1]
	up.attach(t, ctx, p, 0, time.Now(), []string{"0"})
	up.direction, down.direction = estimate.Upload, estimate.Download
	down.clock, down.flight, down.profile, down.model = up.clock, up.flight, p, up.model
	up.fixtureBase, down.fixtureBase = 10, 90
	r.endpoints[0] = up.life
	r.endpoints[1], err = session.NewLifecycle(ctx, []string{"0"})
	assertProcessOK(t, err)
	r.file = filepath.Join(t.TempDir(), processDB)
	r.literal = uint64(len(fixtureText(1, feedbackUnit)))
	r.limits = retention.Limits{Bytes: 41 * r.literal, Reserve: r.literal, Slots: 4, Records: 128}
	r.store, err = retention.OpenDiskStore(r.file, processAccount, r.limits, true, time.Second)
	assertProcessOK(t, err)
	return demand
}

func (r *sharedBudgetRun) checkDebt(t *testing.T) {
	t.Helper()
	ledger := r.store.Ledger()
	before := ledger.Snapshot()
	for _, slot := range r.slots {
		if id, err := ledger.Reserve(slot, 1, false); id != 0 || !errors.Is(err, retention.ErrCapacity) || !reflect.DeepEqual(ledger.Snapshot(), before) {
			t.Fatal("data consumed reserve", id, err)
		}
	}
	// Use a separate copy to check the protected reserve. No control body
	// is sent and the authoritative store must remain unchanged.
	clone, err := retention.Restore(before, processAccount, r.limits, func(retention.Snapshot) error { return nil })
	assertProcessOK(t, err)
	if _, err := clone.Reserve(r.slots[3], r.literal, true); err != nil {
		t.Fatal("lost control reserve", err)
	}
	if _, err := clone.Reserve(r.slots[0], 1, true); !errors.Is(err, retention.ErrCapacity) {
		t.Fatal("exceeded absolute budget", err)
	}
	r.reopen(t)
}
