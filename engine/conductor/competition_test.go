package conductor

import (
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// A command and its delivery may finish in either order. Neither one alone
// authorizes a new device to take a draining account.
func TestStreamCompetingDevices(t *testing.T) {
	d := ProfileDemand{testDemand(0, 8, 255)}
	p := testProfile(t, testBudget(8, 1), d)
	a := attach(t, p, 0)
	var owners [8]AccountOwner
	var busy [8][2]Ticket
	grant := func(f *Flight, dir estimate.Direction, path int, at time.Duration) Ticket {
		t.Helper()
		g, wait, err := f.BeginStream(f.epoch, dir, path, []uint64{64, 32, 32}, at)
		if err != nil || wait != 0 || g.Ticket.Path() != path || g.Writes != 3 || g.Bytes != 128 {
			t.Fatal("group", path, g, wait, err)
		}
		return g.Ticket
	}
	for i := range owners {
		owners[i] = expectStart(t, p, 2, 0, i)
		verifiedPair(t, p, a, owners[i])
		busy[i] = [2]Ticket{grant(a, up, i, 0), grant(a, down, i, 0)}
	}
	d[1] = testDemand(1, 4, 240)
	updateProfile(t, p, d)
	b := attach(t, p, 1)
	if v := p.Snapshot(); v.Usable[0] != 15 || v.Draining[0] != 240 || v.Sockets != 32 {
		t.Fatal("unexpected drain")
	}
	denyStart(t, p, p.Revision(), 2, ErrBusy)
	var first Ticket
	for j, i := range []int{6, 7, 5, 4} {
		t0 := time.Duration(20+j*10) * ms
		x, y := busy[i][up], busy[i][down]
		if a.Finish(x, t0, estimate.Measured) != nil || a.WriterDone(y, true, t0) != nil || p.Joined(owners[i]) != ErrBusy {
			t.Fatal("outstanding callbacks")
		}
		if a.WriterDone(x, false, t0+ms) != nil || p.Joined(owners[i]) != ErrBusy {
			t.Fatal("outstanding download")
		}
		denyStart(t, p, p.Revision(), 2, ErrBusy)
		if a.Finish(y, t0+2*ms, estimate.Measured) != nil || p.Joined(owners[i]) != nil {
			t.Fatal("settled path could not join")
		}
		h := expectStart(t, p, 2, 1, i)
		verifiedPair(t, p, b, h)
		if j == 0 {
			// The first transferred writer can serve a request while all
			// other transferred accounts still have old commands.
			first = grant(b, up, i, t0+2*ms)
			if p.Snapshot().Draining[0].Count() != 3 || a.WriterDone(first, false, t0+3*ms) != ErrTicket ||
				b.Finish(x, t0+3*ms, estimate.Measured) != ErrTicket || p.Failed(owners[i]) != ErrRevision {
				t.Fatal("cross-device callback accepted")
			}
		}
		owners[i] = h
	}
	// Rotate the second session while its first command is still live.
	d[1].Generation++
	updateProfile(t, p, d)
	for _, i := range []int{4, 5, 7} {
		if p.Joined(owners[i]) != nil {
			t.Fatal("idle account stuck")
		}
	}
	denyStart(t, p, p.Revision(), 2, ErrBusy)
	if b.WriterDone(first, true, 60*ms) != nil || p.Joined(owners[6]) != ErrBusy || p.Detach(p.Revision(), b) != ErrBusy {
		t.Fatal("detached with a live delivery")
	}
	for _, pair := range busy[:4] {
		for _, k := range pair {
			if a.WriterDone(k, true, 70*ms) != nil || a.Finish(k, 70*ms, estimate.Measured) != nil {
				t.Fatal("unrelated writer disturbed")
			}
		}
	}
	if b.Finish(first, 80*ms, estimate.Measured) != nil || p.Joined(owners[6]) != nil || p.Detach(p.Revision(), b) != nil {
		t.Fatal("old flight did not drain")
	}
	c, err := p.Attach(p.Revision(), 1, 80*ms, b.cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := 4; i < 8; i++ {
		verifiedPair(t, p, c, expectStart(t, p, 2, 1, i))
	}
	current := grant(c, up, 6, 81*ms)
	if c.WriterDone(first, false, 82*ms) != ErrTicket || c.Finish(first, 82*ms, estimate.Measured) != ErrTicket ||
		c.WriterDone(current, true, 83*ms) != nil || c.Finish(current, 84*ms, estimate.Measured) != nil {
		t.Fatal("replacement confused with previous generation")
	}
	if v := p.Snapshot(); v.Sockets != 32 || v.Usable != (Assignments{15, 240}) || v.Draining != (Assignments{}) ||
		v.Failed != (Assignments{}) || v.Starting != (Assignments{}) {
		t.Fatal("incorrect final ownership")
	}
	for _, dir := range []estimate.Direction{up, down} {
		if a.lanes[dir].sample.VerifiedBytes != 1024 || a.lanes[dir].used != 0 ||
			b.lanes[dir].used != 0 || c.lanes[dir].used != 0 {
			t.Fatal("accounting mismatch")
		}
	}
}

// The two devices can issue tickets with the same epoch, sequence,
// direction, path and receipt slot. They remain distinct even when a
// shared owner fails and is subsequently replaced.
func TestStreamSharedMailbox(t *testing.T) {
	d := ProfileDemand{testDemand(0, 1, 1), testDemand(1, 1, 1)}
	d[0].Share, d[1].Share = true, true
	p := testProfile(t, testBudget(1, 2), d)
	a, b := attach(t, p, 0), attach(t, p, 1)
	ha := expectStart(t, p, 2, 0, 0)
	verifiedPair(t, p, a, ha)
	hb := expectStart(t, p, 2, 1, 0)
	verifiedPair(t, p, b, hb)
	x, _, err := a.BeginStream(1, up, 0, []uint64{512, 512}, 0)
	if err != nil || x.Bytes != 1024 {
		t.Fatal(err)
	}
	y, _, err := b.BeginStream(1, up, 0, []uint64{32, 48}, 0)
	if err != nil || y.Bytes != 80 {
		t.Fatal(err)
	}
	match := x.Ticket
	match.owner = b
	if match != y.Ticket || b.WriterDone(x.Ticket, false, ms) != ErrTicket ||
		a.Finish(y.Ticket, ms, estimate.Measured) != ErrTicket {
		t.Fatal("ticket collision")
	}
	if a.WriterDone(x.Ticket, false, 2*ms) != nil || p.Joined(ha) != ErrBusy ||
		p.Retiring(hb) || p.Snapshot().Sockets != 8 {
		t.Fatal("failure escaped its owner")
	}
	if b.WriterDone(y.Ticket, true, 3*ms) != nil || b.Finish(y.Ticket, 4*ms, estimate.Measured) != nil {
		t.Fatal("other participant blocked")
	}
	z, _, err := b.BeginStream(1, down, 0, []uint64{96, 64}, 5*ms)
	if err != nil || z.Bytes != 160 {
		t.Fatal("sibling path", err)
	}
	if a.Finish(x.Ticket, 6*ms, estimate.Ambiguous) != nil || p.Joined(ha) != nil ||
		p.Reconcile(p.Revision(), d, Assignments{1}) != nil {
		t.Fatal("retry failed")
	}
	replacement := expectStart(t, p, 2, 0, 0)
	verifiedPair(t, p, a, replacement)
	if p.Failed(ha) != ErrRevision || p.Retiring(replacement) || p.Retiring(hb) ||
		b.Finish(z.Ticket, 7*ms, estimate.Measured) != nil || b.WriterDone(z.Ticket, true, 8*ms) != nil {
		t.Fatal("rebind invalidated unrelated download")
	}
	if a.lanes[up].sample.Ambiguous != 1 || a.lanes[up].sample.VerifiedBytes != 0 ||
		b.lanes[up].sample.VerifiedBytes != 80 || b.lanes[down].sample.VerifiedBytes != 160 {
		t.Fatal("device accounting crossed")
	}
}
