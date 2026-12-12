package session

import (
	"bytes"
	"errors"
	"io"
	"sort"
	"sync"
)

var (
	ErrWindow   = errors.New("receive offset outside admitted window")
	ErrConflict = errors.New("inconsistent receive bytes or final offset")
	ErrBudget   = errors.New("receive budget exhausted")
	ErrGap      = errors.New("no contiguous receive bytes")
	ErrReset    = errors.New("receive buffer reset")
)

// ReceiveBudget reserves each admitted stream window and separately counts
// unique queued payload. Admission cannot overcommit credit: out-of-order
// bytes on other streams cannot consume a stream's reserved progress capacity.
// This does not account for Go object/allocator overhead; each buffer also
// caps segment count independently. No I/O or background work is performed.
type ReceiveBudget struct {
	mu                     sync.Mutex
	limit, committed, used uint64
}

func NewReceiveBudget(limit uint64) (*ReceiveBudget, error) {
	if limit == 0 || limit > 1<<30 {
		return nil, ErrBudget
	}
	return &ReceiveBudget{limit: limit}, nil
}
func (b *ReceiveBudget) admit(n uint64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.limit-b.committed {
		return false
	}
	b.committed += n
	return true
}
func (b *ReceiveBudget) retire(window, queued uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if window > b.committed || queued > b.used {
		panic("receive budget invariant")
	}
	b.committed -= window
	b.used -= queued
}
func (b *ReceiveBudget) Committed() uint64 { b.mu.Lock(); defer b.mu.Unlock(); return b.committed }
func (b *ReceiveBudget) reserve(n uint64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.committed-b.used {
		return false
	}
	b.used += n
	return true
}
func (b *ReceiveBudget) release(n uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.used {
		panic("receive budget invariant")
	}
	b.used -= n
}
func (b *ReceiveBudget) Used() uint64 { b.mu.Lock(); defer b.mu.Unlock(); return b.used }

type segment struct {
	offset uint64
	data   []byte
}

func (s segment) end() uint64 { return s.offset + uint64(len(s.data)) }

// ReceiveBuffer is a bounded reference for authenticated, offset-addressed
// byte delivery. The caller authenticates and validates the session/stream
// identity before calling Insert; this is not a wire parser. Only application
// consumption returns credit. It never waits for a missing range internally.
// Duplicate consumed prefixes are ignored because they cannot change bytes
// already delivered; overlaps still resident in the buffer must match exactly.
type ReceiveBuffer struct {
	mu               sync.Mutex
	budget           *ReceiveBudget
	window           uint64
	maxSegments      int
	consumed, queued uint64
	parts            []segment
	headDiscarded    int // consumed prefix still held by the first segment
	final            uint64
	finished, reset  bool
}

func NewReceiveBuffer(window uint64, maxSegments int, budget *ReceiveBudget) (*ReceiveBuffer, error) {
	if window == 0 || window > 64<<20 || maxSegments < 1 || maxSegments > 4096 || budget == nil {
		return nil, ErrWindow
	}
	if !budget.admit(window) {
		return nil, ErrBudget
	}
	return &ReceiveBuffer{budget: budget, window: window, maxSegments: maxSegments}, nil
}

// Insert checks every overlapping byte before changing any state. Only new
// gaps are copied unless bounded segment coalescing is required. The shared
// logical budget is charged before copies are made. Coalescing can briefly
// retain old and new backing arrays.
func (r *ReceiveBuffer) Insert(offset uint64, data []byte) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reset {
		return 0, ErrReset
	}
	n := uint64(len(data))
	if n == 0 || n > ^uint64(0)-offset {
		return 0, ErrWindow
	}
	end := offset + n
	if r.finished && end > r.final {
		return 0, ErrConflict
	}
	if end <= r.consumed {
		return 0, nil
	}
	if end-r.consumed > r.window {
		return 0, ErrWindow
	}
	if offset < r.consumed {
		data = data[int(r.consumed-offset):]
		offset = r.consumed
	}
	// The common disjoint cases do not require an overlap scan or sort.
	// Preserve the same segment cap and missing-prefix reservation as the
	// general path. If adjacency requires coalescing, fall through.
	if len(r.parts) == 0 || offset >= r.parts[len(r.parts)-1].end() {
		first := offset
		if len(r.parts) > 0 {
			first = r.parts[0].offset
		}
		limit := r.maxSegments
		if first != r.consumed {
			limit--
		}
		if len(r.parts) < limit {
			unique := end - offset
			if !r.budget.reserve(unique) {
				return 0, ErrBudget
			}
			r.parts = append(r.parts, segment{offset, bytes.Clone(data)})
			r.queued += unique
			return unique, nil
		}
	} else if end <= r.parts[0].offset {
		limit := r.maxSegments
		if offset != r.consumed {
			limit--
		}
		if len(r.parts) < limit {
			unique := end - offset
			if !r.budget.reserve(unique) {
				return 0, ErrBudget
			}
			r.parts = append(r.parts, segment{})
			copy(r.parts[1:], r.parts[:len(r.parts)-1])
			r.parts[0] = segment{offset, bytes.Clone(data)}
			r.queued += unique
			return unique, nil
		}
	}
	// First establish the complete set of uncovered ranges and validate all
	// existing overlaps. No partial state mutation is allowed on conflict.
	type gap struct{ from, to uint64 }
	var gaps []gap
	cursor := offset
	var unique uint64
	for _, s := range r.parts {
		if s.end() <= offset {
			continue
		}
		if s.offset >= end {
			break
		}
		lo, hi := max(s.offset, offset), min(s.end(), end)
		if lo < hi && !bytes.Equal(s.data[int(lo-s.offset):int(hi-s.offset)], data[int(lo-offset):int(hi-offset)]) {
			return 0, ErrConflict
		}
		if cursor < lo {
			gaps = append(gaps, gap{cursor, lo})
			unique += lo - cursor
		}
		cursor = max(cursor, hi)
	}
	if cursor < end {
		gaps = append(gaps, gap{cursor, end})
		unique += end - cursor
	}
	if unique == 0 {
		return 0, nil
	}
	// The segment cap cannot strand the missing leading range. If no
	// contiguous prefix is present, preserve one slot for that range. When
	// physical pieces would exceed the cap, coalesce adjacent ranges only;
	// never merge over a gap or change already validated bytes.
	type piece struct {
		segment
		fresh bool
	}
	pieces := make([]piece, 0, len(r.parts)+len(gaps))
	for _, x := range r.parts {
		pieces = append(pieces, piece{x, false})
	}
	for _, g := range gaps {
		pieces = append(pieces, piece{segment{g.from, data[int(g.from-offset):int(g.to-offset)]}, true})
	}
	sort.Slice(pieces, func(i, j int) bool { return pieces[i].offset < pieces[j].offset })
	limit := r.maxSegments
	if pieces[0].offset != r.consumed {
		limit--
	}
	merge := len(pieces) > limit
	if merge {
		groups := 1
		for i := 1; i < len(pieces); i++ {
			if pieces[i-1].end() != pieces[i].offset {
				groups++
			}
		}
		if groups > limit {
			return 0, ErrBudget
		}
	}
	if !r.budget.reserve(unique) {
		return 0, ErrBudget
	}
	next := make([]segment, 0, min(len(pieces), r.maxSegments))
	if !merge {
		for _, p := range pieces {
			if p.fresh {
				p.data = bytes.Clone(p.data)
			}
			next = append(next, p.segment)
		}
	} else {
		for i := 0; i < len(pieces); {
			j := i + 1
			end := pieces[i].end()
			for j < len(pieces) && pieces[j].offset == end {
				end = pieces[j].end()
				j++
			}
			if j == i+1 {
				p := pieces[i]
				if p.fresh {
					p.data = bytes.Clone(p.data)
				}
				next = append(next, p.segment)
			} else {
				if i == 0 {
					// The combined head starts at its first unread byte.
					r.headDiscarded = 0
				}
				start := pieces[i].offset
				combined := make([]byte, int(end-start))
				for _, p := range pieces[i:j] {
					copy(combined[int(p.offset-start):], p.data)
				}
				next = append(next, segment{start, combined})
			}
			i = j
		}
	}
	r.parts = next
	r.queued += unique
	return unique, nil
}

// Finish records an authenticated final byte offset, possibly before gaps
// have been filled. The same final offset is idempotent; another is a conflict.
func (r *ReceiveBuffer) Finish(offset uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reset {
		return ErrReset
	}
	if r.finished {
		if r.final != offset {
			return ErrConflict
		}
		return nil
	}
	if offset < r.consumed {
		return ErrConflict
	}
	if offset-r.consumed > r.window {
		return ErrWindow
	}
	if len(r.parts) > 0 && r.parts[len(r.parts)-1].end() > offset {
		return ErrConflict
	}
	r.final = offset
	r.finished = true
	return nil
}

// Read is nonblocking. It returns ErrGap if the next byte is not yet present,
// io.EOF only after the final offset is consumed, or ErrReset after cancellation.
// A successful read releases exactly its application-consumed bytes.
func (r *ReceiveBuffer) Read(dst []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reset {
		return 0, ErrReset
	}
	if len(dst) == 0 {
		return 0, nil
	}
	if r.finished && r.consumed == r.final {
		return 0, io.EOF
	}
	n := 0
	for len(dst) > n && len(r.parts) > 0 && r.parts[0].offset == r.consumed {
		s := &r.parts[0]
		k := copy(dst[n:], s.data)
		n += k
		r.consumed += uint64(k)
		r.queued -= uint64(k)
		if k == len(s.data) {
			r.headDiscarded = 0
			r.parts[0] = segment{}
			if len(r.parts) == 1 {
				r.parts = r.parts[:0]
			} else {
				r.parts = r.parts[1:]
			}
		} else {
			s.offset += uint64(k)
			s.data = s.data[k:]
			// Only the contiguous head can be partially consumed. Copy a
			// small suffix once at least 64 KiB and 3/4 of its allocation
			// have been consumed. Successive copies shrink geometrically.
			r.headDiscarded += k
			if r.headDiscarded >= 64<<10 && r.headDiscarded >= 3*len(s.data) {
				s.data = bytes.Clone(s.data)
				r.headDiscarded = 0
			}
		}
	}
	if n == 0 {
		return 0, ErrGap
	}
	r.budget.release(uint64(n))
	return n, nil
}

// Reset permanently retires the buffer and releases its outstanding memory.
func (r *ReceiveBuffer) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reset {
		return
	}
	r.budget.retire(r.window, r.queued)
	r.queued = 0
	r.headDiscarded = 0
	r.parts = nil
	r.reset = true
}

type ReceiveStatus struct {
	Consumed, Queued, Contiguous, WindowLimit, Final uint64
	Segments                                         int
	Finished, Reset                                  bool
}

func (r *ReceiveBuffer) Status() ReceiveStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	limit := r.consumed + r.window
	if limit < r.consumed {
		limit = ^uint64(0)
	}
	cursor := r.consumed
	for _, p := range r.parts {
		if p.offset != cursor {
			break
		}
		cursor = p.end()
	}
	return ReceiveStatus{Consumed: r.consumed, Queued: r.queued, Contiguous: cursor - r.consumed, WindowLimit: limit, Final: r.final, Segments: len(r.parts), Finished: r.finished, Reset: r.reset}
}
