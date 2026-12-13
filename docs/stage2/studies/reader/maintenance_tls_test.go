package imap

import (
	"context"
	"testing"
	"time"

	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// Each subtest transfers in one direction. The spare advertises readiness
// in both directions. No second stream or field timing is implied.
func TestMailboxMaintenanceTLS(t *testing.T) {
	for i, name := range []string{"upload", "download"} {
		t.Run(name, func(t *testing.T) { maintenanceRound(t, estimate.Direction(i)) })
	}
}

func maintenanceRound(t *testing.T, direction estimate.Direction) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	var j jointDevice
	defer func() { cancel(); j.workers.Wait() }()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var paths [2]feedbackPath
	var cfg [2]TLSConfig
	budget := conductor.ProfileBudget{Count: 4, Sockets: 8}
	for i := range budget.Count {
		budget.PerAccount[i] = 4
	}
	for i := range paths {
		cfg[i] = paths[i].fixture(t, ctx)
	}
	p, err := conductor.NewProfile(budget)
	check(err)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{{Generation: 1, Target: 2, Allowed: 15}}, conductor.Assignments{}))
	j.direction = direction
	j.attach(t, ctx, p, 0, time.Now(), []string{"0", "1", "2", "3"})
	now := func() time.Duration { return time.Since(j.clock) }
	debt := func(n int) {
		t.Helper()
		if p.Snapshot().Sockets != n || j.life.Status().Owners != n {
			t.Fatal("role accounting", n)
		}
	}
	for i := range paths {
		g := reserveGrant(t, p, j.flight, j.life, 0, i)
		g.direction = direction
		check(g.openFixture(cfg[i], 1))
		g.verifyGrant(t, p, j.life, 0, j.clock)
		paths[i].grant = g
	}
	debt(8)
	old, spare := paths[0].grant, paths[1].grant
	w, err := j.flight.BindAccountWriter(spare.owner, direction^1, now())
	check(err)
	check(w.SetReady(true, now()))
	held := j.begin(t, &paths[0])
	j.read(t, held)
	j.consume(t, held)
	check(p.BeginMaintenance(p.Revision(), old.owner))
	if p.DrainReady(old.owner) || p.Joined(old.owner) != conductor.ErrBusy || old.writer.SetReady(true, now()) != conductor.ErrWriter {
		t.Fatal("verified receipt released outstanding command")
	}
	send := func(path int) {
		t.Helper()
		x := j.begin(t, &paths[path])
		j.read(t, x)
		j.consume(t, x)
		j.respond(t, x, false)
	}
	send(1)
	debt(8)
	j.respond(t, held, false)
	if !p.DrainReady(old.owner) {
		t.Fatal("retirement stuck")
	}
	old.close()
	check(p.Joined(old.owner))
	debt(4)
	next := reserveGrant(t, p, j.flight, j.life, 0, 0)
	next.direction = direction
	check(next.openFixture(cfg[0], 1))
	debt(8)
	next.slot, next.cursor, next.ledger = old.slot, old.cursor, old.ledger
	next.writer, err = j.flight.BindAccountWriter(next.owner, direction, now())
	check(err)
	if p.Failed(old.owner) != conductor.ErrRevision || next.writer.SetReady(true, now()) != conductor.ErrWriter {
		t.Fatal("stale ownership or premature admission")
	}

	// Reopen the existing generation without resetting the reader frontier.
	// UID inventory alone cannot authorize a replacement.
	read := next.conn[session.ControlReader]
	lease := next.lease.Context()
	inspect := func(ids ...int) {
		n := len(ids)
		var literals uint64
		for _, id := range ids {
			literals += uint64(len(fixtureText(id, feedbackUnit)))
		}
		t.Helper()
		r, err := read.ReviewRetention(lease, next.ledger, "0", next.slot)
		check(err)
		if r != (retention.Review{Visible: n, Both: retention.Charge{Records: n, Bytes: literals}}) {
			t.Fatalf("inventory %+v", r)
		}
	}
	if _, err := read.ReviewRetention(lease, next.ledger, "1", next.slot); err != retention.ErrEvidence {
		t.Fatal("foreign inventory", err)
	}
	inspect(100, 1)
	body := fixtureText(500, feedbackUnit)
	id, err := next.ledger.Reserve(next.slot, uint64(len(body)), false)
	check(err)
	tag, err := next.conn[session.ControlWriter].Append(lease, next.slot.Folder, body)
	check(err)
	check(next.ledger.Confirm(next.slot, id, uint32(tag.UID)))
	next.verify(t, session.ControlReader, id, body)
	if tag != next.cursor || tag.UID <= old.cursor.UID || !j.life.CurrentAccount(next.lease) {
		t.Fatal("reverification")
	}
	check(p.Verified(next.owner))
	check(next.writer.SetReady(true, now()))
	paths[0].grant = next
	send(0)
	inspect(100, 1, 500, 3)
	if paths[0].commits.Load() != 4 || paths[1].commits.Load() != 2 {
		t.Fatal("duplicate or missing publication")
	}
	j.report(t, 3)
	check(p.Reconcile(p.Revision(), conductor.ProfileDemand{}, conductor.Assignments{}))
	for _, g := range []*grantFixture{next, spare} {
		g.close()
		check(p.Joined(g.owner))
	}
	debt(0)
	check(j.life.Close(ctx))
	check(p.Detach(p.Revision(), j.flight))
}
