package conductor

// NewQueuedProfile tracks first-grant ties across decisions. The ordinary
// profile and PlanAccounts keep their original device-index tie break.
// A waiting device can benefit from a vacancy but creates no eviction timer.
func NewQueuedProfile(b ProfileBudget) (*Profile, error) {
	p, err := NewProfile(b)
	if err != nil {
		return nil, err
	}
	p.queue = new(firstGrants)
	return p, nil
}

type firstGrants [ProfileDevices]uint64

// Rank only devices tied on both user grants and zero device grants.
// Keep primary owners first. For comparable vacancies, previous borrowers
// precede continuous waiters. Rejecting a plan cannot change these ranks.
func (q *firstGrants) order(prev *ProfileView, effective *ProfileDemand, keep *AccountPlan) (rank firstGrants) {
	for i, d := range effective {
		switch {
		case d.Target == 0 || d.Allowed == 0:
			continue
		case keep.Primary[i]&d.Allowed != 0:
			continue
		case d.Share && keep.Extra[i]&d.Allowed != 0:
			rank[i] = 1
		case q[i] != 0 && prev.Demand[i].Generation == d.Generation && prev.Demand[i].Allowed&d.Allowed != 0:
			rank[i] = q[i]
		default:
			// Reconcile rejects MaxUint64 before this increment.
			rank[i] = prev.Revision + 1
		}
	}
	return rank
}

func (q *firstGrants) remember(rank *firstGrants, plan *AccountPlan) {
	for i, t := range rank {
		q[i] = 0
		if t > 1 && plan.Granted(i) == 0 {
			q[i] = t
		}
	}
}

// Prefer an existing primary grant. Among remaining ties, try the devices
// that can use otherwise unclaimed capacity before moving another owner.
// This is a planning preference. It never authorizes use of a draining slot.
func (m *matching) unclaimed() Accounts {
	if m.priority == nil {
		return 0
	}
	var spare Accounts
	for a, c := range m.capacity {
		if c > 0 {
			spare |= 1 << a
		}
	}
	for i, mask := range m.preferred {
		if d := m.demand[i]; d.Target > 0 {
			spare &^= mask & d.Allowed
		}
	}
	return spare
}

func (m *matching) earlier(i, other int, spare Accounts) bool {
	if m.priority == nil {
		return false
	}
	a, b := m.priority[i], m.priority[other]
	if a != 0 && b != 0 {
		x, y := m.demand[i].Allowed&spare != 0, m.demand[other].Allowed&spare != 0
		if x != y {
			return x
		}
	}
	return a < b
}

// In the sharing pass two devices of the same user may already have one
// grant each. If the first has retained its borrowed account and has
// a narrower authorization, let the second keep an eligible borrowed account
// before taking it away for the first. Both must request the same count.
// Matching still decides whether a compatible assignment is possible.
func (m *matching) retainBorrower(i, first int) bool {
	if m.priority == nil || m.base[i] == 0 || m.current[first]&m.preferred[first] == 0 {
		return false
	}
	a, b := m.demand[i], m.demand[first]
	if a.User != b.User || a.Target != b.Target || b.Allowed&^a.Allowed != 0 || a.Allowed == b.Allowed {
		return false
	}
	return m.preferred[i]&a.Allowed&^m.base[i] != 0 &&
		m.preferred[first]&b.Allowed&^m.current[first] == 0
}
