package conductor

import "testing"

func expectStart(t *testing.T, p *Profile, limit, device, account int) AccountOwner {
	t.Helper()
	before := p.Revision()
	s, err := p.ReserveNext(before, limit)
	v := p.Snapshot()
	if err != nil || s.Device != device || s.Account != account || !p.valid(s.Owner) ||
		s.Owner.device != device || s.Owner.account != account || v.Starting[device]&(1<<account) == 0 || v.Revision != before+1 {
		t.Fatalf("want %d/%d, got %d/%d err=%v", device, account, s.Device, s.Account, err)
	}
	return s.Owner
}

func denyStart(t *testing.T, p *Profile, rev uint64, limit int, want error) {
	t.Helper()
	before := *p
	if got, err := p.ReserveNext(rev, limit); err != want || got != (AccountStart{}) || *p != before {
		t.Fatal("unexpected selection or mutation", got, err)
	}
}

func TestReserveNextFairness(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 3), testDemand(0, 2, 12), testDemand(1, 4, 240)}
	p := testProfile(t, testBudget(8, 1), d)
	rev := p.Revision()
	denyStart(t, p, rev, 0, ErrBudget)
	a := expectStart(t, p, 2, 0, 0)
	denyStart(t, p, rev, 2, ErrRevision)
	b := expectStart(t, p, 2, 2, 4)
	denyStart(t, p, p.Revision(), 2, ErrBusy)
	if p.Verified(b) != nil {
		t.Fatal("verify")
	}
	c := expectStart(t, p, 2, 1, 2)
	if p.Verified(c) != nil {
		t.Fatal("verify")
	}
	// One slow device still occupies half the setup budget.
	for _, pair := range [][2]int{{2, 5}, {0, 1}, {2, 6}, {1, 3}, {2, 7}} {
		h := expectStart(t, p, 2, pair[0], pair[1])
		if p.Verified(h) != nil {
			t.Fatal("verification")
		}
	}
	if p.Verified(a) != nil || p.Snapshot().Sockets != 32 {
		t.Fatal("final grant")
	}
	denyStart(t, p, p.Revision(), 2, ErrBusy)
}

func TestReserveNextSharing(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 3), testDemand(1, 2, 3)}
	d[0].Share, d[1].Share = true, true
	p := testProfile(t, testBudget(2, 2), d)
	var shared [2]AccountOwner
	for i := range 4 {
		next, err := p.ReserveNext(p.Revision(), 4)
		if err != nil {
			t.Fatal(err)
		}
		plan := p.Snapshot().Plan
		if (plan.Primary[next.Device]&(1<<next.Account) != 0) != (i < 2) {
			t.Fatal("premature sharing")
		}
		if i >= 2 {
			shared[next.Device] = next.Owner
		}
	}
	if !p.valid(shared[0]) || !p.valid(shared[1]) || p.Snapshot().Sockets != 16 {
		t.Fatal("shared owners")
	}
}

func TestReserveNextRecovery(t *testing.T) {
	d := ProfileDemand{testDemand(0, 2, 3)}
	p := testProfile(t, testBudget(4, 2), d)
	first := reserve(t, p, 0, 0)
	denyStart(t, p, p.Revision(), 1, ErrBusy)
	d[0].Generation++
	d[0].Allowed = 4
	d[1] = testDemand(1, 2, 9)
	updateProfile(t, p, d)
	other := expectStart(t, p, 1, 1, 3)
	denyStart(t, p, p.Revision(), 2, ErrBusy)
	if p.Joined(first) != nil {
		t.Fatal("join")
	}
	replacement := expectStart(t, p, 2, 0, 2)
	if p.Failed(replacement) != nil || p.Verified(first) != ErrRevision {
		t.Fatal("late verification")
	}
	last := expectStart(t, p, 2, 1, 0)
	if p.Verified(last) != nil || p.Verified(other) != nil || p.Joined(replacement) != nil {
		t.Fatal("recovery")
	}
	denyStart(t, p, p.Revision(), 1, ErrBusy)
	if p.Reconcile(p.Revision(), d, Assignments{4}) != nil {
		t.Fatal("retry")
	}
	h := expectStart(t, p, 1, 0, 2)
	if p.Verified(replacement) != ErrRevision || p.Verified(h) != nil {
		t.Fatal("old owner reused")
	}
}

func TestReserveNextOldFlight(t *testing.T) {
	d := ProfileDemand{testDemand(0, 1, 1), testDemand(1, 1, 2)}
	p := testProfile(t, testBudget(2, 1), d)
	f, err := p.Attach(p.Revision(), 0, 0, Config{Accounts: 2, Unit: 1024, Ceiling: 32 << 10, Target: 200 * ms})
	if err != nil {
		t.Fatal(err)
	}
	d[0].Generation++
	updateProfile(t, p, d)
	other := expectStart(t, p, 2, 1, 1)
	denyStart(t, p, p.Revision(), 2, ErrBusy)
	if p.Detach(p.Revision(), f) != nil || p.Verified(other) != nil {
		t.Fatal("unrelated flight blocked")
	}
	expectStart(t, p, 1, 0, 0)
}

func TestReserveNextLastDevice(t *testing.T) {
	const devices = ProfileDevices
	b := testBudget(15, 4)
	b.Sockets = devices * RolesPerAccount
	var d ProfileDemand
	for i := range d {
		d[i] = testDemand(i%ProfileUsers, 1, 0x7fff)
		d[i].Share = true
	}
	p := testProfile(t, b, d)
	var seen [devices]bool
	for range devices {
		next, err := p.ReserveNext(p.Revision(), 1)
		if err != nil || seen[next.Device] || p.Verified(next.Owner) != nil {
			t.Fatal("missing or duplicate grant", next.Device, err)
		}
		seen[next.Device] = true
	}
	denyStart(t, p, p.Revision(), 1, ErrBusy)
}
