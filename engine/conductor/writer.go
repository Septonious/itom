package conductor

import (
	"errors"
	"time"

	"itom.local/engine/estimate"
)

var ErrWriter = errors.New("unbound, stale or retired writer")

// Writer identifies one physical owner within an already granted direction
// and path. Only the scheduler calls these methods. A worker sends its
// callbacks to that scheduler, never mutates the handle and never copies it.
type Writer struct {
	owner           *Flight
	dir             estimate.Direction
	path            int
	command         uint64
	ready, retiring bool
}

type writerTable [2][maxAccounts]*Writer

// NewWriterFlight opts into exclusive command ownership on top of responsive
// pacing. No socket or account is acquired. The session owner authorizes and
// joins physical workers. A new flight starts with no usable writers.
func NewWriterFlight(epoch uint64, at time.Duration, cfg Config) (*Flight, error) {
	f, err := NewResponsiveFlight(epoch, at, cfg)
	if err != nil {
		return nil, err
	}
	f.writers = new(writerTable)
	return f, nil
}

// BindWriter registers a cold owner after authorization. Rebind requires
// retirement and settlement of both command and flight liabilities.
func (f *Flight) BindWriter(epoch uint64, d estimate.Direction, path int, at time.Duration) (*Writer, error) {
	if f.binding != nil {
		return nil, ErrWriter
	}
	return f.bindWriter(epoch, d, path, at)
}

func (f *Flight) bindWriter(epoch uint64, d estimate.Direction, path int, at time.Duration) (*Writer, error) {
	if epoch != f.epoch {
		return nil, ErrEpoch
	}
	if f.writers == nil || d > estimate.Download || path < 0 || path >= f.cfg.Accounts || at < f.last {
		return nil, ErrInput
	}
	if old := f.writers[d][path]; old != nil {
		if !old.retiring || old.command != 0 || f.lanes[d].hasWork(path) {
			return nil, ErrBusy
		}
	}
	w := &Writer{owner: f, dir: d, path: path}
	f.writers[d][path] = w
	f.last = at
	return w, nil
}

func (l *lane) hasWork(path int) bool {
	for i := range l.work[path] {
		if l.work[path][i].id != 0 {
			return true
		}
	}
	return false
}

// SetReady enables new work only after the caller has verified the path.
// A temporary pause never cancels admitted commands or discards receipts.
func (w *Writer) SetReady(ready bool, at time.Duration) error {
	if w == nil || w.owner == nil || w.retiring || w.owner.writers[w.dir][w.path] != w {
		return ErrWriter
	}
	if b := w.owner.binding; ready && b != nil && b.profile.view.Usable[b.device]&(1<<w.path) == 0 {
		return ErrWriter
	}
	if at < w.owner.last {
		return ErrInput
	}
	w.owner.last = at
	w.ready = ready
	return nil
}

// Retire permanently fences the handle. Call when surrendering an owner.
// Callers must still join the worker before binding its replacement.
func (w *Writer) Retire(at time.Duration) error {
	if err := w.SetReady(false, at); err != nil {
		return err
	}
	w.retiring = true
	return nil
}

// Path is the physical path selected for this grant. Logical ordering stays
// with the source stream even when the preferred writer is occupied.
func (t Ticket) Path() int { return t.path }

// BeginAvailable selects and reserves a writer and a paced ticket atomically
// on the scheduler. A zero retry on ErrBusy requires a readiness, completion
// or policy event. No waiting queue or timer is created here.
func (f *Flight) BeginAvailable(epoch uint64, d estimate.Direction, preferred int, n uint64, at time.Duration) (Ticket, time.Duration, error) {
	if epoch != f.epoch {
		return Ticket{}, 0, ErrEpoch
	}
	if f.writers == nil || d > estimate.Download || preferred < 0 || preferred >= f.cfg.Accounts || n == 0 || n > f.cfg.Unit || at < f.last {
		return Ticket{}, 0, ErrInput
	}
	l := &f.lanes[d]
	occupied := 0
	for i := 0; i < f.cfg.Accounts; i++ {
		p := (preferred + i) % f.cfg.Accounts
		w := f.writers[d][p]
		if w == nil || !w.ready {
			continue
		}
		if w.command != 0 {
			occupied++
			continue
		}
		// Retiring writers are never ready. A completed command can
		// still have all sixteen receipt slots in use.
		free := false
		for j := range l.work[p] {
			if l.work[p][j].id == 0 {
				free = true
				break
			}
		}
		if !free {
			continue
		}
		t, retry, err := f.admit(epoch, d, p, n, at, paced)
		if err == nil {
			w.command = t.id
		}
		return t, retry, err
	}
	// A physical stall cannot count as a gap in application demand.
	f.last = at
	l.blocked = true
	if f.binding != nil {
		f.binding.blocked[d] = max(f.binding.blocked[d], occupied)
	}
	// Repeatedly spacing work behind busy writers can stack two
	// independent waits. Use the existing minimum interval briefly, only
	// with multiple live commands and recent clean, high-volume progress.
	// Preserve all byte, slot and pacing checks, including pressure vetoes.
	cfg := f.cfg
	if occupied >= 2 && l.threshold <= cfg.Target && l.paceRTT > 0 &&
		l.limit == cfg.Ceiling && l.limit >= pacingBatches*cfg.Unit &&
		l.sample.VerifiedBytes >= l.limit/2 && cleanService(l.sample) {
		l.burst = max(l.burst, 2*MinTick)
	}
	return Ticket{}, 0, ErrBusy
}

// WriterDone records the end of physical occupancy independently of Finish.
// Even a timed-out ticket owns the writer until the command worker returns.
// An unusable connection must be retired and replaced before accepting work.
func (f *Flight) WriterDone(t Ticket, usable bool, at time.Duration) error {
	if f.writers == nil || t.owner != f || t.epoch != f.epoch || t.id == 0 {
		return ErrTicket
	}
	w := f.writers[t.dir][t.path]
	if w == nil || w.command != t.id {
		return ErrTicket
	}
	if at < f.last {
		return ErrInput
	}
	f.last = at
	w.command = 0
	if !usable {
		if b := f.binding; b != nil {
			p := b.profile
			h := AccountOwner{p, b.device, t.path, p.owners[b.device][t.path]}
			// A command can fail after a planned drain has closed
			// admission. Fence that account until an explicit retry,
			// without carrying a previous generation's failure forward.
			if !w.retiring || p.planned(h) {
				return p.Failed(h)
			}
		}
		w.ready = false
		w.retiring = true
	}
	return nil
}
