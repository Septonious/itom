package conductor

import "errors"

var ErrRevision = errors.New("stale profile revision or account owner")

// ProfileView is a copy. Requested, desired and verified capacity are
// distinct. Starting and Draining still consume the full socket budget.
// Failed remains excluded until an explicit retry or a new generation.
type ProfileView struct {
	Revision                           uint64
	Demand                             ProfileDemand
	Plan                               AccountPlan
	Starting, Usable, Draining, Failed Assignments
	Sockets                            int
	PerAccount                         [maxAccounts]int
}

// Profile is a single-scheduler state machine for one fixed, authorized
// account inventory and socket budget. Never copy it or call from workers.
// Mailbox identities behind slot indices are fixed for its lifetime.
type Profile struct {
	queue       *firstGrants
	maintenance uint64 // unique owner ID during a voluntary drain
	flights     [ProfileDevices]*Flight
	budget      ProfileBudget
	view        ProfileView
	generations [ProfileDevices]uint64
	fenced      Assignments // prior session owners that still have to join
	owners      [ProfileDevices][maxAccounts]uint64
}

// AccountOwner is an opaque reservation for a complete set of roles.
// Its lifetime can span several plans in the same session generation.
type AccountOwner struct {
	profile         *Profile
	device, account int
	id              uint64
}

func NewProfile(b ProfileBudget) (*Profile, error) {
	if !b.valid(&ProfileDemand{}) {
		return nil, ErrBudget
	}
	return &Profile{budget: b, view: ProfileView{Revision: 1}}, nil
}

func (p *Profile) Snapshot() ProfileView { return p.view }
func (p *Profile) Revision() uint64      { return p.view.Revision }

func (p *Profile) current(rev uint64) bool {
	return rev != 0 && rev == p.view.Revision && rev != ^uint64(0)
}

// Reconcile atomically publishes desired assignments. An authenticated
// device slot must advance its generation on rebind, including after a
// disconnect. The caller explicitly names previously failed accounts
// eligible for another attempt. A stale read cannot authorize a retry.
func (p *Profile) Reconcile(expected uint64, d ProfileDemand, retry Assignments) error {
	return p.reconcile(expected, d, retry, false)
}

func (p *Profile) reconcile(expected uint64, d ProfileDemand, retry Assignments, adaptive bool) error {
	if !p.current(expected) {
		return ErrRevision
	}
	if !p.budget.valid(&d) {
		return ErrBudget
	}
	// An identical request advances the revision. Keep its allocation
	// when eligible. Re-ranking the newly selected borrowers can otherwise
	// retire a healthy device on the next identical call. A failure can
	// invalidate a planned grant even when demand has not changed.
	if p.queue != nil && d == p.view.Demand && retry == (Assignments{}) && p.planEligible() {
		p.view.Revision++
		return nil
	}
	next := p.view
	effective := d
	preferred := next.Plan
	for i, v := range d {
		old := next.Demand[i]
		if v.Generation != 0 && (v.Generation < p.generations[i] ||
			(v.Generation == p.generations[i] && (v.Generation != old.Generation || v.User != old.User))) {
			return ErrEpoch
		}
		if v.Generation != old.Generation {
			next.Failed[i] = 0
			preferred.Primary[i], preferred.Extra[i] = 0, 0
		}
		if retry[i]&^(next.Failed[i]&v.Allowed) != 0 || retry[i]&next.Draining[i] != 0 {
			return ErrRevision
		}
		next.Failed[i] &^= retry[i]
		effective[i].Allowed &^= next.Failed[i]
	}
	var priority *firstGrants
	var order firstGrants
	if p.queue != nil {
		order = p.queue.order(&next, &effective, &preferred)
		priority = &order
	}
	plan, err := planAccounts(p.budget, effective, preferred, priority)
	if err != nil {
		return err
	}
	for i, v := range d {
		keep := plan.Granted(i)
		if v.Generation != next.Demand[i].Generation {
			keep = 0
		}
		removed := (next.Starting[i] | next.Usable[i]) &^ keep
		p.retire(i, removed)
		if f := p.flights[i]; !adaptive && f != nil && v != next.Demand[i] {
			// A manual override supersedes the entire demand streak.
			f.binding.feedback = nil
		}
		next.Draining[i] |= removed
		if v.Generation != next.Demand[i].Generation {
			if f := p.flights[i]; f != nil {
				f.binding.clearHistory()
			}
			p.fenced[i] = next.Draining[i]
		}
		next.Starting[i] &= keep
		next.Usable[i] &= keep
		p.generations[i] = max(p.generations[i], v.Generation)
	}
	if p.queue != nil {
		p.queue.remember(priority, &plan)
	}
	next.Plan, next.Demand = plan, d
	next.Revision++
	p.view = next
	return nil
}

func (p *Profile) planEligible() bool {
	for device, failed := range p.view.Failed {
		if failed&p.view.Plan.Granted(device) != 0 {
			return false
		}
	}
	return true
}

// Reserve charges all four sockets before starting any work. A new device
// generation must wait for its old owners, and no account can change hands
// during its drain. An unrelated device on another mailbox can proceed.
func (p *Profile) Reserve(expected uint64, device, account int) (AccountOwner, error) {
	if !p.current(expected) {
		return AccountOwner{}, ErrRevision
	}
	v := &p.view
	if account < 0 || account >= p.budget.Count || v.Plan.Granted(device)&(1<<account) == 0 {
		return AccountOwner{}, ErrBudget
	}
	if f := p.flights[device]; f != nil && f.epoch != v.Demand[device].Generation {
		return AccountOwner{}, ErrEpoch
	}
	bit := Accounts(1) << account
	if p.owners[device][account] != 0 || p.fenced[device] != 0 || v.Failed[device]&bit != 0 ||
		v.Sockets+RolesPerAccount > p.budget.Sockets ||
		v.PerAccount[account]+RolesPerAccount > p.budget.PerAccount[account] {
		return AccountOwner{}, ErrBusy
	}
	for _, drain := range v.Draining {
		if drain&bit != 0 {
			return AccountOwner{}, ErrBusy
		}
	}
	v.Revision++
	p.owners[device][account] = v.Revision
	v.Starting[device] |= bit
	v.Sockets += RolesPerAccount
	v.PerAccount[account] += RolesPerAccount
	return AccountOwner{p, device, account, v.Revision}, nil
}

func (p *Profile) valid(h AccountOwner) bool {
	return p != nil && h.profile == p && h.id != 0 && p.owners[h.device][h.account] == h.id
}

// Retiring is also true for stale handles. Stop using those owners.
func (p *Profile) Retiring(h AccountOwner) bool {
	return !p.valid(h) || p.view.Draining[h.device]&(1<<h.account) != 0
}

// Verified requires end-to-end evidence for this exact reservation.
// Completion of connection setup alone is insufficient.
func (p *Profile) Verified(h AccountOwner) error {
	if p.Retiring(h) {
		return ErrRevision
	}
	v, bit := &p.view, Accounts(1)<<h.account
	if v.Starting[h.device]&bit == 0 || v.Revision == ^uint64(0) {
		return ErrRevision
	}
	v.Starting[h.device] &^= bit
	v.Usable[h.device] |= bit
	v.Revision++
	return nil
}

// Failed retires a starting or usable owner. A fault during a planned
// drain also excludes that account. No implicit retry or release.
func (p *Profile) Failed(h AccountOwner) error {
	if !p.valid(h) {
		return ErrRevision
	}
	v, bit := &p.view, Accounts(1)<<h.account
	if v.Draining[h.device]&bit != 0 {
		if !p.planned(h) {
			return ErrRevision
		}
		p.maintenance = 0
	}
	v.Starting[h.device] &^= bit
	v.Usable[h.device] &^= bit
	p.retire(h.device, bit)
	v.Failed[h.device] |= bit
	v.Draining[h.device] |= bit
	v.Revision = saturatingRevision(v.Revision)
	return nil
}

// Joined is an acknowledgement from the owner loop after cancellation,
// worker join and release of all local role leases. Never call on timeout
// alone. It cannot settle any flight, delivery or mailbox liability.
func (p *Profile) Joined(h AccountOwner) error {
	if !p.valid(h) || !p.Retiring(h) {
		return ErrRevision
	}
	v, bit := &p.view, Accounts(1)<<h.account
	if !p.DrainReady(h) {
		return ErrBusy
	}
	if p.maintenance == h.id {
		p.maintenance = 0
	}
	p.owners[h.device][h.account] = 0
	v.Draining[h.device] &^= bit
	p.fenced[h.device] &^= bit
	v.PerAccount[h.account] -= RolesPerAccount
	v.Sockets -= RolesPerAccount
	v.Revision = saturatingRevision(v.Revision)
	return nil
}

// At exhaustion allow shutdown acknowledgements but never admit new work.
func saturatingRevision(n uint64) uint64 {
	if n == ^uint64(0) {
		return n
	}
	return n + 1
}
