package conductor

import (
	"time"

	"itom.local/engine/estimate"
)

// MaxStreamWrites bounds the work examined for one grant.
const MaxStreamWrites = 16

// StreamGrant is a single physical command and receipt. Writes is the
// number of consecutive application writes covered by that command.
type StreamGrant struct {
	Ticket Ticket
	Bytes  uint64
	Writes int
}

// BeginStream tries to admit a whole prefix of an already ready byte
// stream. Supply contiguous lengths for one authorized session and stream,
// within a single generation, application window and retention reservation.
// Never combine datagrams, control records or independent streams. Preserve
// each write's original ready time and offset until confirmed.
//
// No timer waits for more input. Even if several writes are ready, the
// first write gets the same chance as a call to BeginAvailable on its own.
// On failure nothing is consumed. The caller owns the lengths and payload.
func (f *Flight) BeginStream(epoch uint64, d estimate.Direction, preferred int, lengths []uint64, at time.Duration) (StreamGrant, time.Duration, error) {
	if epoch != f.epoch {
		return StreamGrant{}, 0, ErrEpoch
	}
	if d > estimate.Download || !f.validLengths(lengths) {
		return StreamGrant{}, 0, ErrInput
	}

	l := &f.lanes[d]
	room := min(f.cfg.Unit, l.limit-min(l.used, l.limit))
	if at < l.refill {
		room = min(room, l.batchRoom(f.cfg.Unit))
	}
	// Always submit the head, even under debt. The regular admission
	// path owns blocked demand, pacing wakeups and all accounting.
	count, n := 1, lengths[0]
	for count < len(lengths) && n < room && lengths[count] <= room-n {
		n += lengths[count]
		count++
	}
	ticket, retry, err := f.BeginAvailable(epoch, d, preferred, n, at)
	if err != nil {
		return StreamGrant{}, retry, err
	}
	return StreamGrant{Ticket: ticket, Bytes: n, Writes: count}, 0, nil
}

// A credit cut may leave a full or overdrawn pacing batch.
func (l *lane) batchRoom(unit uint64) uint64 {
	size := max(unit, l.limit/pacingBatches)
	return size - min(size, l.sent)
}

func (f *Flight) validLengths(lengths []uint64) bool {
	if len(lengths) == 0 || len(lengths) > MaxStreamWrites {
		return false
	}
	for _, n := range lengths {
		if n == 0 || n > f.cfg.Unit {
			return false
		}
	}
	return true
}
