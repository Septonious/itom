package conductor

import (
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
	chosen := -1
	p := int(f.lanes[d].nextHead)
	if p >= len(heads) {
		p = 0
	}
	for range heads {
		h := heads[p]
		if h.Bytes != 0 {
			if h.Bytes > f.cfg.Unit || h.Preferred < 0 || h.Preferred >= f.cfg.Accounts {
				return -1, Ticket{}, 0, ErrInput
			}
			if chosen < 0 {
				chosen = p
			}
		}
		p++
		if p == len(heads) {
			p = 0
		}
	}
	if chosen < 0 {
		f.last = at
		return -1, Ticket{}, 0, ErrBusy
	}
	h := heads[chosen]
	k, retry, err := f.BeginAvailable(epoch, d, h.Preferred, h.Bytes, at)
	if err != nil {
		return -1, Ticket{}, retry, err
	}
	f.lanes[d].nextHead = uint8(chosen + 1)
	return chosen, k, 0, nil
}
