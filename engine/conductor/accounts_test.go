package conductor

import (
	"math/rand/v2"
	"testing"
)

func testBudget(accounts, copies int) ProfileBudget {
	b := ProfileBudget{Count: accounts, Sockets: accounts * copies * RolesPerAccount}
	for i := range accounts {
		b.PerAccount[i] = copies * RolesPerAccount
	}
	return b
}

func testDemand(user, target int, mask Accounts) AccountDemand {
	return AccountDemand{User: user, Target: target, Generation: 1, Allowed: mask}
}

func TestAccountsSequential(t *testing.T) {
	b := testBudget(15, 2)
	var d ProfileDemand
	d[0] = testDemand(0, 4, 0x7fff)
	d[1] = testDemand(1, 4, 0x7fff)
	p, err := PlanAccounts(b, d, AccountPlan{})
	if err != nil || p.Granted(0) != 15 || p.Granted(1) != 240 {
		t.Fatalf("two users %v %v", p, err)
	}
	d[0].Target = 8
	q, err := PlanAccounts(b, d, p)
	if err != nil || q.Granted(0) != 0xf0f || q.Granted(1) != 240 {
		t.Fatal("expansion moved a healthy owner", q)
	}
	d[1].Target = 8
	q, err = PlanAccounts(b, d, q)
	if err != nil || q.Granted(0).Count() != 8 || q.Granted(1).Count() != 7 || q.Granted(0)&q.Granted(1) != 0 {
		t.Fatal("unexpected sharing", q)
	}
	d[1].Share = true
	q, err = PlanAccounts(b, d, q)
	if err != nil || q.Granted(1).Count() != 8 || q.Extra[1] != 1 || q.Granted(0)&q.Granted(1) != 1 {
		t.Fatal("missing shared grant", q)
	}
}

func TestAccountsFairSocketLimit(t *testing.T) {
	// Five users and 20 devices request 640 sockets. Give four users one
	// device each and the fifth 16. Exactly two complete grants per user fit.
	b := testBudget(15, 20)
	b.Sockets = 43
	var d ProfileDemand
	for i := range 20 {
		d[i] = testDemand(min(i, 4), 8, 0x7fff)
		d[i].Share = true
	}
	p, err := PlanAccounts(b, d, AccountPlan{})
	if err != nil {
		t.Fatal(err)
	}
	var counts [5]int
	for i := range 20 {
		counts[d[i].User] += p.Granted(i).Count()
	}
	if counts != [5]int{2, 2, 2, 2, 2} || p.Granted(4).Count() != 1 || p.Granted(5).Count() != 1 {
		t.Fatal(counts, p)
	}
	b.Sockets = 640
	q, err := PlanAccounts(b, d, p)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		if q.Granted(i).Count() != 8 {
			t.Fatalf("device %d: %v", i, q)
		}
	}
}

func TestAccountsConstrained(t *testing.T) {
	b := testBudget(3, 1)
	var d ProfileDemand
	d[0], d[1], d[2] = testDemand(0, 1, 3), testDemand(1, 1, 6), testDemand(2, 1, 1)
	prev := AccountPlan{Primary: Assignments{1, 2, 4}}
	p, err := PlanAccounts(b, d, prev)
	if err != nil || p.Primary != (Assignments{2, 4, 1}) {
		t.Fatal("constrained device starved", p, err)
	}
	b.PerAccount[0] = 3
	p, err = PlanAccounts(b, d, p)
	if err != nil || p.Granted(2) != 0 || p.Granted(0) != 2 || p.Granted(1) != 4 {
		t.Fatal("partial socket set", p)
	}
	b.Sockets = 0
	p, err = PlanAccounts(b, d, p)
	if err != nil || p != (AccountPlan{}) {
		t.Fatal("zero budget granted", p)
	}
}

func TestAccountsInvalid(t *testing.T) {
	for _, change := range []func(*ProfileBudget, *ProfileDemand){
		func(b *ProfileBudget, _ *ProfileDemand) { b.Count = maxAccounts + 1 },
		func(b *ProfileBudget, _ *ProfileDemand) { b.Sockets = -1 },
		func(b *ProfileBudget, _ *ProfileDemand) { b.PerAccount[0] = -1 },
		func(b *ProfileBudget, _ *ProfileDemand) { b.PerAccount[2] = 4 },
		func(_ *ProfileBudget, d *ProfileDemand) { d[0].User = ProfileUsers },
		func(_ *ProfileBudget, d *ProfileDemand) { d[0].Target = 3 },
		func(_ *ProfileBudget, d *ProfileDemand) { d[0].Allowed = 4 },
		func(_ *ProfileBudget, d *ProfileDemand) { d[0].Generation = 0 },
	} {
		b, d := testBudget(2, 1), ProfileDemand{testDemand(0, 2, 3)}
		change(&b, &d)
		if p, err := PlanAccounts(b, d, AccountPlan{}); err != ErrBudget || p != (AccountPlan{}) {
			t.Fatal(b, d, p, err)
		}
	}
}

func checkAccounts(t *testing.T, b ProfileBudget, d ProfileDemand, p AccountPlan) {
	t.Helper()
	var used [maxAccounts]int
	var occupied Accounts
	total := 0
	for i, v := range d {
		grants := p.Granted(i)
		if grants&^v.Allowed != 0 || grants.Count() > v.Target || p.Primary[i]&occupied != 0 ||
			p.Primary[i]&p.Extra[i] != 0 || (!v.Share && p.Extra[i] != 0) {
			t.Fatalf("invalid device %d %+v %v", i, v, p)
		}
		occupied |= p.Primary[i]
		for a := range b.Count {
			if grants&(1<<a) != 0 {
				used[a] += RolesPerAccount
				total += RolesPerAccount
				if used[a] > b.PerAccount[a] || total > b.Sockets {
					t.Fatal("socket overrun", b, p)
				}
			}
		}
	}
	for _, mask := range p.Extra {
		if mask&^occupied != 0 {
			t.Fatal("shared unoccupied account", p)
		}
	}
}

func TestAccountsRetarget(t *testing.T) {
	r := rand.New(rand.NewPCG(101, 205))
	var previous AccountPlan
	for trial := range 500 {
		b := testBudget(1+r.IntN(maxAccounts), 1)
		b.Sockets = r.IntN(656)
		for a := range b.Count {
			b.PerAccount[a] = r.IntN(49)
		}
		var d ProfileDemand
		for i := range 1 + r.IntN(ProfileDevices) {
			d[i] = testDemand(r.IntN(ProfileUsers), r.IntN(b.Count+1), Accounts(r.Uint32()&(1<<b.Count-1)))
			d[i].Share = r.IntN(2) == 0
		}
		p, err := PlanAccounts(b, d, previous)
		if err != nil {
			t.Fatal(err)
		}
		checkAccounts(t, b, d, p)
		again, err := PlanAccounts(b, d, p)
		if err != nil || again != p {
			t.Fatalf("churn on unchanged inputs %d\\n%v\\n%v", trial, p, again)
		}
		previous = p
	}
}

func BenchmarkAccounts(b *testing.B) {
	for _, tc := range []struct {
		name                             string
		users, devices, accounts, copies int
	}{
		{"typical", 5, 20, 15, 2}, {"ceiling", 10, 50, 20, 50},
	} {
		b.Run(tc.name, func(b *testing.B) {
			budget := testBudget(tc.accounts, tc.copies)
			var d ProfileDemand
			for i := range tc.devices {
				d[i] = testDemand(i%tc.users, tc.accounts, 1<<tc.accounts-1)
				d[i].Share = true
			}
			var p AccountPlan
			b.ReportAllocs()
			for b.Loop() {
				var err error
				p, err = PlanAccounts(budget, d, p)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Enumerate all 4^3 placements independently of the planner. Each account
// is either unused or held by exactly one of three distinct devices.
func largestPrimary(d ProfileDemand) int {
	best := 0
	for placement := range 64 {
		var count [3]int
		total := 0
		for a := range 3 {
			dev := (placement >> (2 * a)) & 3
			if dev == 3 || d[dev].Allowed&(1<<a) == 0 || count[dev] >= d[dev].Target {
				continue
			}
			count[dev]++
			total++
		}
		best = max(best, total)
	}
	return best
}

func TestAccountsPrimaryOracle(t *testing.T) {
	b := testBudget(3, 1)
	var prev AccountPlan
	for fixture := range 4096 {
		var d ProfileDemand
		for i := range 3 {
			config := fixture >> (4 * i)
			d[i] = testDemand(i, 1+(config>>3)&1, Accounts(config&7))
		}
		want := largestPrimary(d)
		p, err := PlanAccounts(b, d, prev)
		if err != nil {
			t.Fatal(err)
		}
		checkAccounts(t, b, d, p)
		if p.Granted(0).Count()+p.Granted(1).Count()+p.Granted(2).Count() != want {
			t.Fatalf("case %d should have placed %d grants, got %v", fixture, want, p)
		}
		prev = p
	}
}

func TestAccountsEnvelope(t *testing.T) {
	b := testBudget(maxAccounts, ProfileDevices)
	var d ProfileDemand
	for i := range d {
		d[i] = testDemand(i%ProfileUsers, maxAccounts, 1<<maxAccounts-1)
		d[i].Share = true
	}
	p, err := PlanAccounts(b, d, AccountPlan{})
	if err != nil {
		t.Fatal(err)
	}
	checkAccounts(t, b, d, p)
	for i, v := range d {
		if p.Granted(i) != v.Allowed {
			t.Fatal("unused assignment", i)
		}
	}
	if n := testing.AllocsPerRun(10, func() { p, err = PlanAccounts(b, d, p) }); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}
