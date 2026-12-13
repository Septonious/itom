package conductor

import (
	"testing"

	"itom.local/engine/estimate"
)

func attach(t *testing.T, p *Profile, i int) *Flight {
	t.Helper()
	f, err := p.Attach(p.Revision(), i, 0, Config{Accounts: p.budget.Count, Unit: 1024, Ceiling: 16 * 1024, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func verifiedPair(t *testing.T, p *Profile, f *Flight, h AccountOwner) [2]*Writer {
	t.Helper()
	var pair [2]*Writer
	for d := range pair {
		w, err := f.BindAccountWriter(h, estimate.Direction(d), f.last)
		if err != nil || w.SetReady(true, f.last) != ErrWriter {
			t.Fatal("unverified writer admitted", err)
		}
		pair[d] = w
	}
	if err := p.Verified(h); err != nil {
		t.Fatal(err)
	}
	for _, w := range pair {
		if err := w.SetReady(true, f.last); err != nil {
			t.Fatal(err)
		}
	}
	return pair
}

func TestDeviceRevocation(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 3)}
	p := testProfile(t, testBudget(2, 1), d)
	f := attach(t, p, 0)
	h, k := reserve(t, p, 0, 0), reserve(t, p, 0, 1)
	w := verifiedPair(t, p, f, h)
	verifiedPair(t, p, f, k)
	a := writerGrant(t, f, estimate.Upload, 0, 0)
	b := writerGrant(t, f, estimate.Download, 0, 0)
	d[0].Allowed = 2
	updateProfile(t, p, d)
	if !p.Retiring(h) || w[0].SetReady(true, ms) != ErrWriter || w[1].SetReady(true, ms) != ErrWriter {
		t.Fatal("revocation ineffective")
	}
	// Settle two liabilities in opposite orders on each direction.
	if f.WriterDone(a, true, ms) != nil || f.Finish(b, ms, estimate.Measured) != nil || p.Joined(h) != ErrBusy {
		t.Fatal("early release")
	}
	c := writerGrant(t, f, estimate.Upload, 1, ms)
	if f.Finish(a, 2*ms, estimate.Measured) != nil || p.Joined(h) != ErrBusy {
		t.Fatal("download command unjoined")
	}
	if f.WriterDone(b, false, 3*ms) != nil || p.Joined(h) != nil || p.Snapshot().Sockets != 4 {
		t.Fatal("old tickets stuck")
	}
	if f.WriterDone(c, true, 4*ms) != nil || f.Finish(c, 4*ms, estimate.Measured) != nil {
		t.Fatal("unrelated work affected")
	}
	if _, err := f.BindAccountWriter(h, estimate.Upload, 4*ms); err != ErrRevision {
		t.Fatal("old owner rebound")
	}
	if _, err := f.BindWriter(1, estimate.Upload, 0, 4*ms); err != ErrWriter {
		t.Fatal("unbound writer admitted")
	}
	if _, err := f.Begin(1, estimate.Upload, 0, 64, 4*ms); err != ErrWriter {
		t.Fatal("unpaced bypass")
	}
}

func TestDeviceFailure(t *testing.T) {
	d := ProfileDemand{testDemand(0, 1, 1)}
	p := testProfile(t, testBudget(1, 1), d)
	f := attach(t, p, 0)
	h := reserve(t, p, 0, 0)
	verifiedPair(t, p, f, h)
	a := writerGrant(t, f, estimate.Upload, 0, 0)
	if f.WriterDone(a, false, ms) != nil || !p.Retiring(h) || p.Joined(h) != ErrBusy {
		t.Fatal("failure released before settlement")
	}
	if _, _, err := f.BeginAvailable(1, estimate.Download, 0, 64, ms); err != ErrBusy {
		t.Fatal("sibling admitted")
	}
	if f.Finish(a, 2*ms, estimate.Ambiguous) != nil || p.Joined(h) != nil {
		t.Fatal("failure remains charged after join")
	}
	if err := p.Reconcile(p.Revision(), d, Assignments{1}); err != nil {
		t.Fatal(err)
	}
	k := reserve(t, p, 0, 0)
	verifiedPair(t, p, f, k)
	if f.WriterDone(a, false, 3*ms) != ErrTicket || p.Retiring(k) {
		t.Fatal("stale event killed new worker")
	}
}

func TestDeviceBinding(t *testing.T) {
	d := ProfileDemand{testDemand(0, 1, 1), testDemand(1, 1, 2)}
	p := testProfile(t, testBudget(2, 1), d)
	f, g := attach(t, p, 0), attach(t, p, 1)
	h := reserve(t, p, 0, 0)
	if _, err := p.Attach(p.Revision(), 0, 0, f.cfg); err != ErrBusy {
		t.Fatal("duplicate flight")
	}
	if _, err := g.BindAccountWriter(h, estimate.Upload, 0); err != ErrRevision {
		t.Fatal("foreign flight")
	}
	if p.Detach(p.Revision(), f) != ErrBusy {
		t.Fatal("abandoned account")
	}
	verifiedPair(t, p, f, h)
	d[0].Generation++
	updateProfile(t, p, d)
	if p.Joined(h) != nil {
		t.Fatal("retirement")
	}
	if _, err := p.Reserve(p.Revision(), 0, 0); err != ErrEpoch {
		t.Fatal("new worker on stale flight")
	}
	if p.Detach(p.Revision(), f) != nil || p.Detach(p.Revision(), f) != ErrRevision {
		t.Fatal("double detach")
	}
	replacement := attach(t, p, 0)
	k := reserve(t, p, 0, 0)
	if _, err := f.BindAccountWriter(k, estimate.Upload, 0); err != ErrRevision {
		t.Fatal("old flight reopened")
	}
	verifiedPair(t, p, replacement, k)
	if _, _, err := replacement.BeginAvailable(1, estimate.Upload, 0, 64, ms); err != ErrEpoch {
		t.Fatal("old epoch dispatch")
	}
	if _, _, err := replacement.BeginAvailable(2, estimate.Upload, 0, 64, ms); err != nil {
		t.Fatal("new generation blocked", err)
	}
}
