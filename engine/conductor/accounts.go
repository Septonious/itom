package conductor

import (
	"errors"
	"math/bits"
)

// Local, bounded slot indices only. These are neither wire IDs nor evidence
// of provider capacity. A profile owner authenticates each session first.
const (
	ProfileUsers    = 10
	ProfileDevices  = 50
	RolesPerAccount = 4
)

var ErrBudget = errors.New("invalid profile account budget or demand")

// Accounts uses bit zero for the first configured mailbox.
type Accounts uint32

func (a Accounts) Count() int { return bits.OnesCount32(uint32(a)) }

// ProfileBudget counts sockets, including the four roles for every device
// using a shared account. Zero denies service. Partial sets are unusable.
type ProfileBudget struct {
	Count, Sockets int
	PerAccount     [maxAccounts]int
}

// AccountDemand describes one already authorized local device slot. A
// zero value disconnects it. A positive generation may park with Target 0.
// Share allows additional grants on occupied mailboxes after the first
// pass. No inference of demand or sharing permission is made here.
type AccountDemand struct {
	Generation   uint64
	User, Target int
	Allowed      Accounts
	Share        bool
}

type ProfileDemand [ProfileDevices]AccountDemand
type Assignments [ProfileDevices]Accounts

// AccountPlan is a desired allocation only. No I/O or lease changes occur.
// Primary is exclusive for the initial pass. Extra may share its accounts.
type AccountPlan struct {
	Primary, Extra Assignments
}

func (p *AccountPlan) Granted(device int) Accounts {
	if p == nil || device < 0 || device >= ProfileDevices {
		return 0
	}
	return p.Primary[device] | p.Extra[device]
}

func (b *ProfileBudget) valid(d *ProfileDemand) bool {
	if b.Count < 1 || b.Count > maxAccounts || b.Sockets < 0 {
		return false
	}
	for i, n := range b.PerAccount {
		if n < 0 || (i >= b.Count && n != 0) {
			return false
		}
	}
	for _, v := range d {
		if v == (AccountDemand{}) {
			continue
		}
		if v.Generation == 0 || v.User < 0 || v.User >= ProfileUsers ||
			v.Target < 0 || v.Target > b.Count || v.Allowed>>b.Count != 0 {
			return false
		}
	}
	return true
}

// PlanAccounts divides primary grants across users before dividing a
// user's share among its devices. Only then may explicit demand borrow
// spare sockets. Previous assignments are preferences, never authority.
func PlanAccounts(b ProfileBudget, d ProfileDemand, previous AccountPlan) (AccountPlan, error) {
	return planAccounts(b, d, previous, nil)
}

func planAccounts(b ProfileBudget, d ProfileDemand, previous AccountPlan, priority *firstGrants) (AccountPlan, error) {
	if !b.valid(&d) {
		return AccountPlan{}, ErrBudget
	}
	var plan AccountPlan
	m := matching{priority: priority, demand: &d, left: b.Sockets / RolesPerAccount}
	for i, n := range b.PerAccount {
		if n >= RolesPerAccount {
			m.capacity[i] = 1
		}
	}
	m.current, m.preferred = &plan.Primary, &previous.Primary
	m.fill(false)
	if m.left > 0 {
		for i, n := range b.PerAccount {
			m.capacity[i] = n/RolesPerAccount - m.usage[i]
		}
		m.base = plan.Primary
		m.current, m.preferred = &plan.Extra, &previous.Extra
		m.fill(true)
	}
	return plan, nil
}

type matching struct {
	priority           *firstGrants
	demand             *ProfileDemand
	base               Assignments
	current, preferred *Assignments
	capacity, usage    [maxAccounts]int
	users              [ProfileUsers]int
	left               int
}

// Freeze a fair count for every participant, then pack in device order.
// A constrained participant can displace a flexible one along an
// alternating path. No one loses a granted count to such a move.
func (m *matching) fill(sharing bool) {
	dst, preferred := m.current, m.preferred
	m.usage = [maxAccounts]int{}
	var blocked [ProfileDevices]bool
	spare := m.unclaimed()
	for m.left > 0 {
		best, fewest, local := -1, 0, 0
		for i, v := range m.demand {
			n := m.base[i].Count() + dst[i].Count()
			if blocked[i] || n >= v.Target || (sharing && !v.Share) {
				continue
			}
			u := m.users[v.User]
			if best < 0 || u < fewest || (u == fewest && n < local) ||
				(u == fewest && n == 0 && local == 0 && m.earlier(i, best, spare)) ||
				(sharing && n == 1 && local == 1 && m.retainBorrower(i, best)) {
				best, fewest, local = i, u, n
			}
		}
		if best < 0 {
			break
		}
		if !m.add(best, new(Accounts)) {
			blocked[best] = true
			continue
		}
		m.users[m.demand[best].User]++
		m.left--
	}

	// Retain valid owners before filling gaps, keeping sequential ranges
	// for unconstrained new devices. The first matching is always feasible.
	original, usage := *dst, m.usage
	var used [maxAccounts]int
	for i, grants := range original {
		dst[i] = 0
		eligible := preferred[i] & m.demand[i].Allowed &^ m.base[i]
		for eligible != 0 && dst[i].Count() < grants.Count() {
			idx := bits.TrailingZeros32(uint32(eligible))
			eligible &= eligible - 1
			if used[idx] < m.capacity[idx] {
				dst[i] |= 1 << idx
				used[idx]++
			}
		}
	}
	m.usage = used
	for i, grants := range original {
		for dst[i].Count() < grants.Count() {
			if !m.add(i, new(Accounts)) {
				*dst, m.usage = original, usage
				return
			}
		}
	}
}

// Visit each account at most once per augmentation. Prefer an unused
// slot over rearranging other devices. All mutations occur on success.
func (m *matching) add(i int, seen *Accounts) bool {
	choices := m.demand[i].Allowed &^ (m.base[i] | m.current[i] | *seen)
	for _, set := range [2]Accounts{choices & m.preferred[i], choices &^ m.preferred[i]} {
		for set != 0 {
			a := bits.TrailingZeros32(uint32(set))
			set &= set - 1
			if m.usage[a] < m.capacity[a] {
				m.usage[a]++
				m.current[i] |= 1 << a
				return true
			}
		}
	}
	for choices&^*seen != 0 {
		a := bits.TrailingZeros32(uint32(choices &^ *seen))
		bit := Accounts(1) << a
		*seen |= bit
		for j, grants := range m.current {
			if grants&bit != 0 && m.add(j, seen) {
				m.current[j] &^= bit
				m.current[i] |= bit
				return true
			}
		}
	}
	return false
}
