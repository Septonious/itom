package conductor

import (
	"testing"

	"itom.local/engine/estimate"
)

func TestMaintenanceJoin(t *testing.T) {
	p, flights, _ := demandPair(t)
	f, g := flights[0], flights[1]
	var owners [4]AccountOwner
	var writers [4][2]*Writer
	for i := range owners {
		owners[i] = reserve(t, p, i/2, i)
		writers[i] = verifiedPair(t, p, flights[i/2], owners[i])
	}
	left, other := owners[0], owners[2]
	snap := p.Snapshot()
	for _, attempt := range []struct {
		rev uint64
		h   AccountOwner
	}{{snap.Revision - 1, left}, {snap.Revision, AccountOwner{}}} {
		if p.BeginMaintenance(attempt.rev, attempt.h) != ErrRevision || p.Snapshot() != snap {
			t.Fatal("stale drain")
		}
	}
	if writers[1][1].SetReady(false, 0) != nil || p.BeginMaintenance(p.Revision(), left) != ErrBusy || p.Snapshot() != snap ||
		writers[1][1].SetReady(true, 0) != nil {
		t.Fatal("no ready download alternate")
	}
	a := writerGrant(t, f, estimate.Upload, 0, 0)
	b := writerGrant(t, f, estimate.Download, 0, 0)
	if p.DrainReady(left) || p.BeginMaintenance(snap.Revision, left) != nil {
		t.Fatal("planned interruption")
	}
	if v := p.Snapshot(); v.Revision != snap.Revision+1 || v.Demand != snap.Demand || v.Plan != snap.Plan ||
		v.Failed != (Assignments{}) || v.Usable[0] != 2 || v.Draining[0] != 1 || v.Sockets != 16 || f.binding.feedback == nil {
		t.Fatal("grants changed")
	}
	blocked := func() {
		t.Helper()
		before := p.Snapshot()
		if p.BeginMaintenance(before.Revision, other) != ErrBusy || p.Snapshot() != before {
			t.Fatal("overlapping maintenance")
		}
	}
	blocked()
	if a.id == 0 || f.WriterDone(a, true, ms) != nil || f.Finish(b, ms, estimate.Measured) != nil || p.DrainReady(left) ||
		p.Joined(left) != ErrBusy || writers[0][0].SetReady(true, ms) != ErrWriter {
		t.Fatal("incomplete retirement")
	}
	// Both old directions can finish and unrelated owners can progress.
	k := writerGrant(t, f, estimate.Upload, 1, ms)
	l := writerGrant(t, g, estimate.Download, 2, ms)
	if f.Finish(a, 2*ms, estimate.Measured) != nil || p.DrainReady(left) || f.WriterDone(b, true, 2*ms) != nil ||
		!p.DrainReady(left) || p.Joined(left) != nil || p.DrainReady(left) {
		t.Fatal("mixed callbacks")
	}
	blocked()
	h := reserve(t, p, 0, 0)
	blocked()
	verifiedPair(t, p, f, h)
	if p.Failed(left) != ErrRevision || p.BeginMaintenance(p.Revision(), left) != ErrRevision || p.Joined(left) != ErrRevision ||
		p.BeginMaintenance(p.Revision(), other) != nil {
		t.Fatal("replacement")
	}
	if f.Finish(k, 3*ms, estimate.Measured) != nil || f.WriterDone(k, true, 3*ms) != nil ||
		g.WriterDone(l, true, 3*ms) != nil || g.Finish(l, 3*ms, estimate.Measured) != nil ||
		!p.DrainReady(other) || p.Joined(other) != nil {
		t.Fatal("unrelated flight blocked")
	}
	updateProfile(t, p, ProfileDemand{})
	for _, o := range []AccountOwner{h, owners[1], owners[3]} {
		if !p.DrainReady(o) || p.Joined(o) != nil {
			t.Fatal("cleanup")
		}
	}
	if p.Snapshot().Sockets != 0 {
		t.Fatal("leaked leases")
	}
}

func TestMaintenanceFailure(t *testing.T) {
	for _, change := range []bool{false, true} {
		p, flights, _ := demandPair(t)
		f := flights[0]
		var first AccountOwner
		for i := range 4 {
			h := reserve(t, p, i/2, i)
			if i == 0 {
				first = h
			}
			verifiedPair(t, p, flights[i/2], h)
		}
		k := writerGrant(t, f, estimate.Upload, 0, 0)
		if p.BeginMaintenance(p.Revision(), first) != nil {
			t.Fatal("begin")
		}
		if change {
			d := p.Snapshot().Demand
			d[0].Generation++
			updateProfile(t, p, d)
		}
		if f.WriterDone(k, false, ms) != nil || f.Finish(k, ms, estimate.Ambiguous) != nil ||
			!p.DrainReady(first) || p.Joined(first) != nil {
			t.Fatal("lost command")
		}
		if change {
			if p.Snapshot().Failed[0] != 0 {
				t.Fatal("old failure reached new generation")
			}
			continue
		}
		if p.Snapshot().Failed[0] != 1 {
			t.Fatal("failure hidden by maintenance")
		}
		if _, err := p.Reserve(p.Revision(), 0, 0); err != ErrBusy {
			t.Fatal("implicit retry")
		}
		if p.Reconcile(p.Revision(), p.Snapshot().Demand, Assignments{1}) != nil {
			t.Fatal("explicit retry")
		}
		verifiedPair(t, p, f, reserve(t, p, 0, 0))
	}
}

func TestMaintenanceSoleOwner(t *testing.T) {
	p := testProfile(t, testBudget(1, 1), ProfileDemand{testDemand(0, 1, 1)})
	f := attach(t, p, 0)
	h := reserve(t, p, 0, 0)
	verifiedPair(t, p, f, h)
	v := p.Snapshot()
	if p.BeginMaintenance(v.Revision, h) != ErrBusy || v != p.Snapshot() {
		t.Fatal("sole writer removed")
	}
}

func TestMaintenanceExplicitFailure(t *testing.T) {
	p := testProfile(t, testBudget(2, 1), ProfileDemand{testDemand(0, 2, 3)})
	f := attach(t, p, 0)
	h := reserve(t, p, 0, 0)
	verifiedPair(t, p, f, h)
	verifiedPair(t, p, f, reserve(t, p, 0, 1))
	first := writerGrant(t, f, estimate.Upload, 0, 0)
	second := writerGrant(t, f, estimate.Download, 0, 0)
	if p.BeginMaintenance(p.Revision(), h) != nil || p.Failed(h) != nil {
		t.Fatal("planned fault")
	}
	v := p.Snapshot()
	if v.Failed[0] != 1 || p.Failed(h) != ErrRevision || p.DrainReady(h) {
		t.Fatal("duplicate fault")
	}
	for _, k := range []Ticket{first, second} {
		if f.WriterDone(k, false, ms) != nil || f.Finish(k, ms, estimate.Ambiguous) != nil {
			t.Fatal("repeated physical failure did not settle")
		}
	}
	if p.Snapshot() != v || !p.DrainReady(h) || p.Joined(h) != nil || p.Reconcile(p.Revision(), v.Demand, Assignments{}) != nil ||
		p.view.Plan.Granted(0) != 2 {
		t.Fatal("unearned replacement")
	}
}

func TestMaintenanceAllocation(t *testing.T) {
	p := testProfile(t, testBudget(2, 1), ProfileDemand{testDemand(0, 2, 3)})
	f := attach(t, p, 0)
	h := reserve(t, p, 0, 0)
	verifiedPair(t, p, f, h)
	verifiedPair(t, p, f, reserve(t, p, 0, 1))
	// Only the decision and readiness probe are on the scheduler path.
	// Restore the exact fixture after each iteration. Rebinding writers
	// and constructing replacement objects are outside the measurement.
	v := p.Snapshot()
	n := testing.AllocsPerRun(100, func() {
		if p.BeginMaintenance(v.Revision, h) != nil || !p.DrainReady(h) {
			t.Fatal("planned drain")
		}
		p.view, p.maintenance = v, 0
		for d := range f.writers {
			w := f.writers[d][0]
			w.ready, w.retiring = true, false
		}
	})
	if n != 0 {
		t.Fatal("allocated on the decision path", n)
	}
}
