package conductor

import "math/bits"

// AccountStart is one charged reservation. Only Owner can authorize a
// later callback. Device and Account are local scheduler indices.
type AccountStart struct {
	Owner           AccountOwner
	Device, Account int
}

// ReserveNext selects one start from the current plan. The caller supplies
// the profile-wide simultaneous setup limit and uses this entry point for
// every start in a bounded campaign. All four roles stay charged until join.
// A failed attempt must retire and join before the same account can restart.
// ErrBusy means wait for new work, verification, a plan change or a join.
func (p *Profile) ReserveNext(expected uint64, limit int) (AccountStart, error) {
	if !p.current(expected) {
		return AccountStart{}, ErrRevision
	}
	if limit <= 0 {
		return AccountStart{}, ErrBudget
	}
	v := &p.view
	if v.Sockets+RolesPerAccount > p.budget.Sockets {
		return AccountStart{}, ErrBusy
	}
	var unavailable Accounts
	var users [ProfileUsers]int
	for i, d := range v.Demand {
		limit -= v.Starting[i].Count()
		if limit <= 0 {
			return AccountStart{}, ErrBusy
		}
		users[d.User] += (v.Starting[i] | v.Usable[i]).Count()
		unavailable |= v.Draining[i]
	}
	for i, n := range v.PerAccount {
		if n+RolesPerAccount > p.budget.PerAccount[i] {
			unavailable |= 1 << i
		}
	}
	// First serve primary allocations. For each pass give priority to
	// users, then devices, with the fewest usable or starting grants.
	// Paused and draining paths cannot block an unrelated start.
	for _, pass := range []*Assignments{&v.Plan.Primary, &v.Plan.Extra} {
		device, account, fewest, local := -1, 0, 0, 0
		for i, d := range v.Demand {
			owned := v.Starting[i] | v.Usable[i]
			free := pass[i] &^ (unavailable | owned | v.Failed[i])
			if free == 0 || p.fenced[i] != 0 {
				continue
			}
			if f := p.flights[i]; f != nil && f.epoch != d.Generation {
				continue
			}
			u, n := users[d.User], owned.Count()
			if device < 0 || u < fewest || (u == fewest && n < local) {
				device, account, fewest, local = i, bits.TrailingZeros32(uint32(free)), u, n
			}
		}
		if device >= 0 {
			owner, err := p.Reserve(expected, device, account)
			if err != nil {
				return AccountStart{}, err
			}
			return AccountStart{Owner: owner, Device: device, Account: account}, nil
		}
	}
	return AccountStart{}, ErrBusy
}
