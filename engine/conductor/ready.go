package conductor

import (
	"math/bits"
	"time"

	"itom.local/engine/estimate"
)

// MaxHeads bounds one scheduling group. A head is the next whole write
// offered by an independent ordered source, never a later offset within it.
const MaxHeads = 64

// WriteHead is a view of one caller-owned source. Bytes is zero when it has
// no ready work or lacks application or retention credit. Preferred is a
// path preference, not the identity of the source.
type WriteHead struct {
	Preferred int
	Bytes     uint64
}

// BeginReady atomically admits one head through BeginAvailable. Keep a
// stable slot for each stream during the epoch. Only advance the returned
// source on success. A busy grant preserves its turn, so smaller writes
// cannot continually take the remaining space from a blocked full write.
// This rotates successful commands, not bytes or bandwidth. It retains
// neither the offered heads nor any payload. A negative slot is no grant.
func (f *Flight) BeginReady(epoch uint64, d estimate.Direction, heads []WriteHead, at time.Duration) (int, Ticket, time.Duration, error) {
	if epoch != f.epoch {
		return -1, Ticket{}, 0, ErrEpoch
	}
	if f.writers == nil || d > estimate.Download || at < f.last || len(heads) == 0 || len(heads) > MaxHeads {
		return -1, Ticket{}, 0, ErrInput
	}
	var ready uint64
	for i, h := range heads {
		if h.Bytes == 0 {
			continue
		}
		if h.Bytes > f.cfg.Unit || h.Preferred < 0 || h.Preferred >= f.cfg.Accounts {
			return -1, Ticket{}, 0, ErrInput
		}
		ready |= 1 << i
	}
	chosen := f.lanes[d].choose(ready)
	if chosen < 0 {
		f.last = at
		return -1, Ticket{}, 0, ErrBusy
	}
	h := heads[chosen]
	k, retry, err := f.BeginAvailable(epoch, d, h.Preferred, h.Bytes, at)
	if err != nil {
		return -1, Ticket{}, retry, err
	}
	f.lanes[d].advance(chosen)
	return chosen, k, 0, nil
}

// choose wraps at the last ready bit even if the caller shortened its
// offer. Move the direction's cursor only on successful admission.
func (l *lane) choose(ready uint64) int {
	if ready == 0 {
		return -1
	}
	if tail := ready & (^uint64(0) << l.nextHead); tail != 0 {
		ready = tail
	}
	return bits.TrailingZeros64(ready)
}

// StreamHead offers contiguous, eligible writes for exactly one stream
// under BeginStream's contract. Use an empty slice for a blocked source.
type StreamHead struct {
	Preferred int
	Lengths   []uint64
}

// BeginReadyStreams rotates commands as in BeginReady, sharing the same
// per-direction cursor. Validate the entire offer before admitting a prefix
// from one slot. Advance only that slot by the returned number of writes.
// No source, length slice or payload is retained.
func (f *Flight) BeginReadyStreams(epoch uint64, d estimate.Direction, heads []StreamHead, at time.Duration) (int, StreamGrant, time.Duration, error) {
	return f.beginStreams(epoch, d, heads, nil, at)
}

// BeginTimedStreams uses the original ready time of each eligible head.
// Supply one monotonic offset per stable slot. Entries with empty lengths
// are ignored. At most two earlier heads can precede a normal turn, so
// an old backlog cannot permanently lock out a newly ready source.
// A rotating head waiting at least 15% of target keeps its turn.
// Equal release times use rotation. No clock read or waiting is introduced.
func (f *Flight) BeginTimedStreams(epoch uint64, d estimate.Direction, heads []StreamHead, since []time.Duration, at time.Duration) (int, StreamGrant, time.Duration, error) {
	if epoch != f.epoch {
		return -1, StreamGrant{}, 0, ErrEpoch
	}
	if len(since) != len(heads) {
		return -1, StreamGrant{}, 0, ErrInput
	}
	return f.beginStreams(epoch, d, heads, since, at)
}

func (l *lane) advance(slot int) {
	l.nextHead = uint8(slot + 1)
	l.earlyGrants = 0
}

func (f *Flight) beginStreams(epoch uint64, d estimate.Direction, heads []StreamHead, since []time.Duration, at time.Duration) (int, StreamGrant, time.Duration, error) {
	if epoch != f.epoch {
		return -1, StreamGrant{}, 0, ErrEpoch
	}
	if f.writers == nil || d > estimate.Download || at < f.last || len(heads) == 0 || len(heads) > MaxHeads {
		return -1, StreamGrant{}, 0, ErrInput
	}
	var ready, oldest uint64
	first := at
	for i, h := range heads {
		if len(h.Lengths) == 0 {
			continue
		}
		if h.Preferred < 0 || h.Preferred >= f.cfg.Accounts || !f.validLengths(h.Lengths) {
			return -1, StreamGrant{}, 0, ErrInput
		}
		ready |= 1 << i
		if since != nil {
			if since[i] < 0 || since[i] > at {
				return -1, StreamGrant{}, 0, ErrInput
			}
			if since[i] < first {
				first, oldest = since[i], 0
			}
			if since[i] == first {
				oldest |= 1 << i
			}
		}
	}
	l := &f.lanes[d]
	chosen := l.choose(ready)
	if chosen < 0 {
		f.last = at
		return -1, StreamGrant{}, 0, ErrBusy
	}
	turn := chosen
	// Once the rotating head has waited 15% of the target, protect
	// its next opportunity even if other streams have older backlogs.
	if oldest != 0 && l.earlyGrants < 2 && at-since[turn] < f.cfg.Target*3/20 {
		chosen = l.choose(oldest)
	}
	h := heads[chosen]
	g, retry, err := f.BeginStream(epoch, d, h.Preferred, h.Lengths, at)
	if err != nil {
		return -1, StreamGrant{}, retry, err
	}
	if chosen == turn {
		l.advance(chosen)
	} else {
		l.earlyGrants++
	}
	return chosen, g, 0, nil
}
