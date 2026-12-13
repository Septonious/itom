package conductor

import (
	"time"

	"itom.local/engine/estimate"
)

// Device flights use the profile's stable account indices. Only eligible
// writers consume credit. Removing a grant must never renumber another
// application's outstanding ticket.
type deviceBinding struct {
	history  *decisionLog
	feedback *feedback
	blocked  [2]int
	profile  *Profile
	device   int
}

// Attach creates the single paced flight for a device generation. The
// scheduler owns both objects. A profile never implicitly replaces a flight.
func (p *Profile) Attach(expected uint64, device int, at time.Duration, cfg Config) (*Flight, error) {
	if !p.current(expected) {
		return nil, ErrRevision
	}
	if device < 0 || device >= ProfileDevices || cfg.Accounts != p.budget.Count {
		return nil, ErrBudget
	}
	gen := p.view.Demand[device].Generation
	if gen == 0 {
		return nil, ErrEpoch
	}
	if p.flights[device] != nil || p.fenced[device] != 0 {
		return nil, ErrBusy
	}
	f, err := NewWriterFlight(gen, at, cfg)
	if err != nil {
		return nil, err
	}
	f.binding = &deviceBinding{profile: p, device: device}
	p.flights[device] = f
	p.view.Revision++
	return f, nil
}

// Detach requires a fully joined device. The old flight stays fenced even
// if an identical configuration is attached later.
func (p *Profile) Detach(expected uint64, f *Flight) error {
	if !p.current(expected) || f == nil || f.binding == nil || f.binding.profile != p ||
		p.flights[f.binding.device] != f {
		return ErrRevision
	}
	i := f.binding.device
	if p.view.Starting[i]|p.view.Usable[i]|p.view.Draining[i] != 0 {
		return ErrBusy
	}
	f.binding.clearHistory()
	f.binding.feedback = nil
	p.flights[i] = nil
	p.view.Revision++
	return nil
}

// BindAccountWriter registers a cold owner on a profile-bound flight.
// Verification and readiness are distinct. A worker can be registered
// before verification but cannot be made ready before it.
func (f *Flight) BindAccountWriter(h AccountOwner, d estimate.Direction, at time.Duration) (*Writer, error) {
	b := f.binding
	if b == nil || b.profile != h.profile || b.device != h.device || b.profile.flights[b.device] != f ||
		b.profile.Retiring(h) || b.profile.view.Demand[b.device].Generation != f.epoch {
		return nil, ErrRevision
	}
	return f.bindWriter(f.epoch, d, h.account, at)
}

// retire stops admission synchronously in the same scheduler turn as a
// drain. Existing tickets remain valid for both callbacks. No per-packet
// profile lookup is needed because retired writers cannot be made ready.
func (p *Profile) retire(device int, mask Accounts) {
	f := p.flights[device]
	if f == nil || mask == 0 {
		return
	}
	for d := range f.writers {
		for path, w := range f.writers[d] {
			if w != nil && mask&(1<<path) != 0 {
				w.ready = false
				w.retiring = true
			}
		}
	}
}

func (f *Flight) settled(path int) bool {
	for d := range f.writers {
		w := f.writers[d][path]
		if w != nil && (!w.retiring || w.command != 0 || f.lanes[d].hasWork(path)) {
			return false
		}
	}
	return true
}
