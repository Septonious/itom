// Package retention models conservative mailbox storage ownership. It never
// issues provider commands. Only verified evidence can release charged bytes.
package retention

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

const GenerationMessages = 128

var (
	ErrCapacity = errors.New("retention budget exhausted")
	ErrEvidence = errors.New("insufficient or inconsistent ownership evidence")
	ErrState    = errors.New("invalid retention state")
)

// Limits apply to one physical account. Ordinary DATA cannot consume Reserve.
// A separate bound on slots and records limits metadata independently of bytes.
type Limits struct {
	Bytes, Reserve uint64
	Slots, Records int
}
type Slot struct {
	Folder, Session, Direction string
	Generation                 uint64
	Validity                   uint32
}
type Record struct {
	ID, Bytes          uint64
	UID, ReceiptUID    uint32
	Terminal, Received bool
	Control            bool
}
type Generation struct {
	Slot    Slot
	Retired bool
	Records []Record
}
type Snapshot struct {
	Account        string
	Limits         Limits
	Next           uint64
	LastGeneration uint64
	Generations    []Generation
}

// Persist must durably commit the complete snapshot before returning nil. It
// must not retain or mutate the supplied slices. A non-nil result means the
// durability outcome is unknown: this ledger fences itself until restored.
type Persist func(Snapshot) error

// Derived only from the last fully validated, committed state. Never
// serialized. Both ordinary and control records count against total bytes.
type remaining struct {
	total, data uint64
	records     int
}

type Ledger struct {
	free    remaining
	mu      sync.Mutex
	s       Snapshot
	persist Persist
	fenced  bool
}

func validLimits(l Limits) bool {
	return l.Bytes > 0 && l.Reserve < l.Bytes && l.Slots > 0 && l.Slots <= 1024 && l.Records >= GenerationMessages && l.Records <= 1<<20
}
func validSlot(s Slot) bool {
	return utf8.ValidString(s.Folder) && utf8.ValidString(s.Session) && s.Folder != "" && !strings.EqualFold(s.Folder, "INBOX") && len(s.Folder) <= 512 && s.Session != "" && len(s.Session) <= 256 && (s.Direction == "up" || s.Direction == "down") && s.Generation != 0 && s.Validity != 0
}
func clone(s Snapshot) Snapshot {
	out := s
	out.Generations = append([]Generation(nil), s.Generations...)
	for i := range out.Generations {
		out.Generations[i].Records = append([]Record(nil), out.Generations[i].Records...)
	}
	return out
}

// Strict order proves uniqueness without allocating a set. Many valid
// snapshots interleave generations or receive evidence out of order.
// Falling back to the ordinary sets preserves those cases and never
// changes the stored order or the per-record validation below.
func increasingIDs(gens []Generation) bool {
	var prev uint64
	for i := range gens {
		records := gens[i].Records
		if len(records) > GenerationMessages {
			return false
		}
		for j := range records {
			if records[j].ID <= prev {
				return false
			}
			prev = records[j].ID
		}
	}
	return true
}

// Skip unresolved entries without forgetting the previous UID. The
// normal validation still rejects conflicting tag and receipt evidence.
func increasingUIDs(records []Record) bool {
	var prev uint32
	for i := range records {
		uid := max(records[i].UID, records[i].ReceiptUID)
		if uid == 0 {
			continue
		}
		if uid <= prev {
			return false
		}
		prev = uid
	}
	return true
}

func validate(s Snapshot) error { return validateSpace(s, nil) }

func validateSpace(s Snapshot, free *remaining) error {
	if !utf8.ValidString(s.Account) || s.Account == "" || len(s.Account) > 256 || !validLimits(s.Limits) || s.Next == 0 || len(s.Generations) > s.Limits.Slots {
		return ErrState
	}
	folders := make(map[string]bool, len(s.Generations))
	var ids map[uint64]bool
	if !increasingIDs(s.Generations) {
		// Do not allocate from a configured maximum or an ID span.
		hint := 0
		for i := range s.Generations {
			hint += min(len(s.Generations[i].Records), GenerationMessages)
		}
		ids = make(map[uint64]bool, hint)
	}
	generations := make(map[uint64]bool, len(s.Generations))
	var all, data uint64
	var uids map[uint32]bool
	n := 0
	for _, g := range s.Generations {
		if !validSlot(g.Slot) || g.Slot.Generation > s.LastGeneration || generations[g.Slot.Generation] || folders[g.Slot.Folder] || len(g.Records) > GenerationMessages || (g.Retired && len(g.Records) != GenerationMessages) {
			return ErrState
		}
		folders[g.Slot.Folder] = true
		generations[g.Slot.Generation] = true
		clear(uids)
		ordered := increasingUIDs(g.Records)
		for _, r := range g.Records {
			if r.ID == 0 || r.ID >= s.Next || r.Bytes == 0 || r.Terminal != (r.UID != 0) || (r.Received != (r.ReceiptUID != 0)) || (r.Terminal && r.Received && r.UID != r.ReceiptUID) || (g.Retired && !r.Received) {
				return ErrState
			}
			if ids != nil {
				if ids[r.ID] {
					return ErrState
				}
				ids[r.ID] = true
			}
			// A terminal UID and authenticated receipt, if both present,
			// already agree. Each nonzero UID belongs to only one record
			// in this generation, including receipt-first deliveries.
			if uid := max(r.UID, r.ReceiptUID); !ordered && uid != 0 {
				if uids == nil {
					uids = make(map[uint32]bool, len(g.Records))
				}
				if uids[uid] {
					return ErrState
				}
				uids[uid] = true
			}
			if r.Bytes > s.Limits.Bytes-all {
				return ErrCapacity
			}
			all += r.Bytes
			if !r.Control {
				if r.Bytes > s.Limits.Bytes-s.Limits.Reserve-data {
					return ErrCapacity
				}
				data += r.Bytes
			}
			n++
		}
	}
	if n > s.Limits.Records {
		return ErrCapacity
	}
	if free != nil {
		*free = remaining{total: s.Limits.Bytes - all, data: s.Limits.Bytes - s.Limits.Reserve - data, records: s.Limits.Records - n}
	}
	return nil
}

// Restore accepts persisted state only for the expected account and limits.
// Pending records remain charged after restart; no inferred refund is possible.
func Restore(s Snapshot, account string, limits Limits, persist Persist) (*Ledger, error) {
	if persist == nil || s.Account != account || s.Limits != limits {
		return nil, ErrState
	}
	var free remaining
	if err := validateSpace(s, &free); err != nil {
		return nil, err
	}
	return &Ledger{s: clone(s), free: free, persist: persist}, nil
}

// New is only for a newly provisioned, empty account ledger. Existing accounts
// must use Restore, not overwrite their durable record.
func New(account string, limits Limits, persist Persist) (*Ledger, error) {
	l, err := Restore(Snapshot{Account: account, Limits: limits, Next: 1}, account, limits, persist)
	if err != nil {
		return nil, err
	}
	if err = persist(clone(l.s)); err != nil {
		return nil, err
	}
	return l, nil
}

// Snapshot returns the last confirmed state for diagnostics, even if fenced.
// After a persistence error it must not be used to replace durable state.
func (l *Ledger) Snapshot() Snapshot { l.mu.Lock(); defer l.mu.Unlock(); return clone(l.s) }

func (l *Ledger) update(fn func(*Snapshot) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fenced {
		return ErrState
	}
	s := clone(l.s)
	if err := fn(&s); err != nil {
		return err
	}
	return l.commitLocked(s)
}

// Always validate the full candidate, even after a successful admission
// check. Publish its derived capacity only once persistence has succeeded.
func (l *Ledger) commitLocked(s Snapshot) error {
	var free remaining
	if err := validateSpace(s, &free); err != nil {
		return err
	}
	if err := l.persist(clone(s)); err != nil {
		l.fenced = true
		return fmt.Errorf("retention persistence uncertain: %w", err)
	}
	l.s, l.free = s, free
	return nil
}

func slotIndex(s *Snapshot, slot Slot) (int, error) {
	for i := range s.Generations {
		if s.Generations[i].Slot == slot {
			return i, nil
		}
	}
	return 0, ErrEvidence
}

func find(s *Snapshot, slot Slot) (*Generation, error) {
	i, err := slotIndex(s, slot)
	if err != nil {
		return nil, err
	}
	return &s.Generations[i], nil
}

// Open assigns an exact physical folder. Generation is a monotonically
// increasing local allocation number across this account, not a wire counter. The same folder cannot be assigned
// to another generation before the previous ownership was verified empty.
// The caller must establish dedicated-folder ownership and provider-canonical
// folder spelling before registration; INBOX is never a generation slot.
func (l *Ledger) Open(slot Slot) error {
	return l.update(func(s *Snapshot) error {
		if !validSlot(slot) || slot.Generation <= s.LastGeneration {
			return ErrState
		}
		for _, g := range s.Generations {
			if g.Slot.Folder == slot.Folder {
				return ErrEvidence
			}
		}
		if len(s.Generations) >= s.Limits.Slots {
			return ErrCapacity
		}
		s.Generations = append(s.Generations, Generation{Slot: slot})
		s.LastGeneration = slot.Generation
		return nil
	})
}

// CheckReserve is an advisory check for the owning scheduler before it
// assigns a writer. It never allocates an ID or authorizes publication.
// Concurrent reservations can consume the available space before Reserve.
func (l *Ledger) CheckReserve(slot Slot, bytes uint64, control bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.checkReserveLocked(slot, bytes, control)
	return err
}

func (l *Ledger) checkReserveLocked(slot Slot, bytes uint64, control bool) (int, error) {
	if l.fenced {
		return 0, ErrState
	}
	i, err := slotIndex(&l.s, slot)
	if err != nil {
		return 0, err
	}
	g := &l.s.Generations[i]
	if g.Retired || len(g.Records) >= GenerationMessages || bytes == 0 || l.s.Next == ^uint64(0) {
		return 0, ErrState
	}
	if l.free.records == 0 || bytes > l.free.total || (!control && bytes > l.free.data) {
		return 0, ErrCapacity
	}
	return i, nil
}

// Reserve must precede publication. Unknown outcomes remain charged.
// The ID is never returned before persistence has succeeded.
func (l *Ledger) Reserve(slot Slot, bytes uint64, control bool) (uint64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, err := l.checkReserveLocked(slot, bytes, control)
	if err != nil {
		return 0, err
	}
	s := clone(l.s)
	id := s.Next
	s.Next++
	g := &s.Generations[i]
	g.Records = append(g.Records, Record{ID: id, Bytes: bytes, Control: control})
	if err := l.commitLocked(s); err != nil {
		return 0, err
	}
	return id, nil
}

// Confirm records an exact terminal APPENDUID observation. The caller must
// already have verified the tagged response, account and mailbox generation.
// A missing or ambiguous response must not call Confirm.
func (l *Ledger) Confirm(slot Slot, id uint64, uid uint32) error {
	return l.applyEvidence(slot, id, uid, terminalTag)
}

// Receive records an already authenticated delivery receipt, not app credit.
// Receipts may arrive before the writer receives its terminal response.
func (l *Ledger) Receive(slot Slot, id uint64, uid uint32) error {
	return l.applyEvidence(slot, id, uid, deliveryReceipt)
}

type evidenceKind bool

const (
	terminalTag     evidenceKind = true
	deliveryReceipt evidenceKind = false
)

// Look only in the exact committed generation while holding the same lock
// through the decision and commit. A replay must match both sources if
// present. Only new evidence needs a detached candidate snapshot.
func (l *Ledger) applyEvidence(slot Slot, id uint64, uid uint32, kind evidenceKind) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fenced {
		return ErrState
	}
	if uid == 0 {
		return ErrEvidence
	}
	i, err := slotIndex(&l.s, slot)
	if err != nil {
		return err
	}
	records := l.s.Generations[i].Records
	target := -1
	for j := range records {
		r := &records[j]
		if r.ID != id {
			if r.UID == uid || r.ReceiptUID == uid {
				return ErrEvidence
			}
			continue
		}
		if (r.Terminal && r.UID != uid) || (r.Received && r.ReceiptUID != uid) {
			return ErrEvidence
		}
		if (kind == terminalTag && r.Terminal) || (kind == deliveryReceipt && r.Received) {
			// Committed state has already passed generation-wide UID uniqueness.
			return nil
		}
		target = j
	}
	if target < 0 {
		return ErrEvidence
	}
	s := clone(l.s)
	r := &s.Generations[i].Records[target]
	if kind == terminalTag {
		r.UID, r.Terminal = uid, true
	} else {
		r.ReceiptUID, r.Received = uid, true
	}
	return l.commitLocked(s)
}

// Retire requires the reader to have verified and left the full generation.
// Retirement need not wait for terminal writer responses. Collection does.
func (l *Ledger) Retire(slot Slot) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fenced {
		return ErrState
	}
	i, err := slotIndex(&l.s, slot)
	if err != nil {
		return err
	}
	g := &l.s.Generations[i]
	if g.Retired {
		return nil
	}
	if len(g.Records) != GenerationMessages {
		return ErrEvidence
	}
	for _, r := range g.Records {
		if !r.Received {
			return ErrEvidence
		}
	}
	s := clone(l.s)
	s.Generations[i].Retired = true
	return l.commitLocked(s)
}

type Collection struct {
	Account string
	Slot    Slot
	UIDs    []uint32
	Bytes   uint64
}

func collection(account string, g *Generation) (Collection, error) {
	if !g.Retired || len(g.Records) != GenerationMessages {
		return Collection{}, ErrEvidence
	}
	c := Collection{Account: account, Slot: g.Slot}
	for _, r := range g.Records {
		if !r.Terminal || !r.Received {
			return Collection{}, ErrEvidence
		}
		c.UIDs = append(c.UIDs, r.UID)
		c.Bytes += r.Bytes
	}
	sort.Slice(c.UIDs, func(i, j int) bool { return c.UIDs[i] < c.UIDs[j] })
	return c, nil
}

// Eligible returns immutable exact ownership evidence for a separate, trusted
// maintenance actor. It is not authorization to delete folders.
func (l *Ledger) Eligible(slot Slot) (Collection, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fenced {
		return Collection{}, ErrState
	}
	g, e := find(&l.s, slot)
	if e != nil {
		return Collection{}, e
	}
	return collection(l.s.Account, g)
}

// EmptyAudit must come from the trusted maintenance actor after exact verified
// collection, successful command tags and an unchanged-generation empty audit.
// An ambiguous response is never enough. This model does not perform collection.
type EmptyAudit struct {
	Collection       Collection
	ObservedValidity uint32
	Remaining        uint32
	TagsOK           bool
}

func (l *Ledger) Release(a EmptyAudit) error {
	return l.update(func(s *Snapshot) error {
		g, e := find(s, a.Collection.Slot)
		if e != nil {
			return e
		}
		c, e := collection(s.Account, g)
		if e != nil {
			return e
		}
		if a.Collection.Account != c.Account || !a.TagsOK || a.Remaining != 0 || a.ObservedValidity != c.Slot.Validity || a.Collection.Bytes != c.Bytes || len(a.Collection.UIDs) != len(c.UIDs) {
			return ErrEvidence
		}
		for i, u := range c.UIDs {
			if a.Collection.UIDs[i] != u {
				return ErrEvidence
			}
		}
		for i := range s.Generations {
			if s.Generations[i].Slot == c.Slot {
				// Delete clears the obsolete backing-array element so it cannot
				// keep retired record storage reachable after local removal.
				s.Generations = slices.Delete(s.Generations, i, i+1)
				if len(s.Generations) == 0 {
					s.Generations = nil
				}
				return nil
			}
		}
		return ErrEvidence
	})
}
