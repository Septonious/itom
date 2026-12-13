package conductor

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

type grantStats struct {
	starts, joins, granted, served, displaced, evicted, waiting, longest int
}

// Simulate prompt joins and verification on an otherwise idle scheduler.
// Never count a desired assignment as usable capacity before its callback.
type grantHarness struct {
	owners [ProfileDevices][maxAccounts]AccountOwner
	live   Assignments
}

func (g *grantHarness) settle(t *testing.T, p *Profile, stats *grantStats) {
	t.Helper()
	for i, mask := range p.view.Draining {
		for mask != 0 {
			a := bits.TrailingZeros32(uint32(mask))
			mask &= mask - 1
			h := g.owners[i][a]
			if !p.Retiring(h) || p.Joined(h) != nil || p.Verified(h) != ErrRevision {
				t.Fatal("old owner not fenced")
			}
			g.owners[i][a] = AccountOwner{}
			g.live[i] &^= 1 << a
			stats.joins++
		}
	}
	for i := range g.live {
		want := p.view.Plan.Granted(i)
		for mask := want &^ g.live[i]; mask != 0; mask &= mask - 1 {
			a := bits.TrailingZeros32(uint32(mask))
			h := reserve(t, p, i, a)
			if p.Verified(h) != nil {
				t.Fatal("failed verification")
			}
			g.owners[i][a] = h
			g.live[i] |= 1 << a
			stats.starts++
		}
		if p.view.Usable[i] != want || g.live[i] != want {
			t.Fatal("incorrect usable grants")
		}
	}
	if p.view.Sockets != (stats.starts-stats.joins)*RolesPerAccount || p.view.Sockets > p.budget.Sockets {
		t.Fatal("incorrect active socket budget")
	}
}

func exerciseGrants(t *testing.T, build func(ProfileBudget) (*Profile, error), key uint64, seeds, steps, low, span int) grantStats {
	const devices = 20
	var stats grantStats
	for seed := range seeds {
		b := testBudget(15, 2)
		b.Sockets = 4 * (low + seed%span)
		p, err := build(b)
		if err != nil {
			t.Fatal(err)
		}
		var d ProfileDemand
		var wait [devices]int
		var g grantHarness
		r := rand.New(rand.NewPCG(key, uint64(seed)))
		for i := range devices {
			d[i] = testDemand(i%5, 8, 0x7fff)
		}
		for round := range steps {
			i := r.IntN(devices)
			old := p.view
			switch r.IntN(5) {
			case 0:
				d[i].Generation++
			case 1:
				d[i].Allowed = Accounts(r.Uint32() & 0x7fff)
			case 2:
				d[i].Share = !d[i].Share
			case 3:
				d[i].Target = r.IntN(16)
			}
			updateProfile(t, p, d)
			a := p.view.Plan
			checkAccounts(t, b, d, a)
			g.settle(t, p, &stats)
			for j := range devices {
				if d[j].Generation != old.Demand[j].Generation {
					wait[j] = 0
				}
				if d[j] == old.Demand[j] {
					before := old.Plan.Granted(j)
					stats.displaced += (before &^ a.Granted(j)).Count()
					if before != 0 && a.Granted(j) == 0 {
						stats.evicted++
					}
				}
				stats.granted += a.Granted(j).Count()
				if a.Granted(j) != 0 {
					stats.served++
					wait[j] = 0
				} else if d[j].Allowed != 0 && d[j].Target > 0 {
					wait[j]++
					stats.longest = max(stats.longest, wait[j])
					if wait[j] > 10 {
						stats.waiting++
					}
				} else {
					wait[j] = 0
				}
			}
			updateProfile(t, p, d)
			if p.view.Plan != a || p.view.Draining != (Assignments{}) {
				t.Fatal("unprompted turnover", seed, round)
			}
		}
		updateProfile(t, p, ProfileDemand{})
		g.settle(t, p, &stats)
		if p.view.Sockets != 0 || stats.starts != stats.joins {
			t.Fatal("owners stranded")
		}
	}
	return stats
}

func TestGrantTurnover(t *testing.T) {
	if testing.Short() {
		t.Skip("full comparative profile campaign")
	}
	for _, c := range []struct {
		key                     uint64
		seeds, steps, low, span int
		// Preserve observed coverage on these exact traces. A policy
		// cannot improve the churn counters by refusing more demand.
		grants, served int
	}{
		{43201, 16, 1000, 6, 16, 215969, 204109},
		{753351, 32, 1250, 4, 24, 539639, 466369},
		{991347, 24, 1500, 3, 24, 521501, 447962},
	} {
		base := exerciseGrants(t, NewProfile, c.key, c.seeds, c.steps, c.low, c.span)
		queued := exerciseGrants(t, NewQueuedProfile, c.key, c.seeds, c.steps, c.low, c.span)
		if queued.granted < c.grants || queued.served < c.served {
			t.Errorf("grant coverage regression for key %d", c.key)
		}
		if queued.starts >= base.starts || queued.displaced >= base.displaced || queued.evicted >= base.evicted ||
			queued.waiting >= base.waiting || queued.longest >= base.longest {
			t.Errorf("first-grant turnover regression for key %d", c.key)
		}
		t.Logf("seed=%d decisions=%d base=%+v queued=%+v", c.key, c.seeds*c.steps, base, queued)
	}
}
