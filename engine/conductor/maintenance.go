package conductor

// BeginMaintenance fences a single verified account for a planned restart.
// Only the scheduler calls it. The grant remains desired and all roles
// stay charged. No cancellation, join, retry or I/O is performed here.
// Unlike a failure, voluntary maintenance can wait for a settled profile
// and a ready alternative in each direction on the affected device.
func (p *Profile) BeginMaintenance(expected uint64, h AccountOwner) error {
	if !p.current(expected) || p.Retiring(h) {
		return ErrRevision
	}
	v := &p.view
	bit := Accounts(1) << h.account
	if v.Usable[h.device]&bit == 0 || v.Draining != (Assignments{}) {
		return ErrBusy
	}
	// A join alone cannot authorize another interruption. Require the
	// current plan, including any replacements, to be verified first.
	for i, usable := range v.Usable {
		if usable != v.Plan.Granted(i) {
			return ErrBusy
		}
	}
	f := p.flights[h.device]
	if f == nil {
		return ErrBusy
	}
	for d := range f.writers {
		available := false
		for path, w := range f.writers[d][:f.cfg.Accounts] {
			if path != h.account && w != nil && w.ready && v.Usable[h.device]&(1<<path) != 0 {
				available = true
				break
			}
		}
		if !available {
			return ErrBusy
		}
	}
	p.retire(h.device, bit)
	v.Usable[h.device] &^= bit
	v.Draining[h.device] |= bit
	p.maintenance = h.id
	v.Revision++
	return nil
}

// Each reservation ID is unique within one profile. A generation
// change fences old reservations even while a drain is still in progress.
func (p *Profile) planned(h AccountOwner) bool {
	return h.id != 0 && p.maintenance == h.id && p.fenced[h.device]&(1<<h.account) == 0
}

// DrainReady is a non-consuming check for the exact retiring owner. It
// covers command and receipt liabilities in both directions. The caller
// must still stop and join the workers and release their leases before
// calling Joined. Mailbox retention and ambiguity have separate lifetimes.
func (p *Profile) DrainReady(h AccountOwner) bool {
	if !p.valid(h) || p.view.Draining[h.device]&(1<<h.account) == 0 {
		return false
	}
	f := p.flights[h.device]
	return f == nil || f.settled(h.account)
}
