package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"

	"itom.local/mailstream/v160"
)

// Each physical reader may have one outstanding fetch. Only the session owner
// snapshots cursors and consumes results; the worker never touches replay,
// receipts, transitions, or mutable lane state. A slow lane cannot delay
// another lane's ready result. Writers are still committed before consumption.
type compactAsyncReaders struct {
	recoveries chan struct{}
	quietStop  chan struct{} // owner-only; readers capture a receive-only signal
	longQuiet  bool          // owner-only; a long quiet watchdog must end on bulk transition
	ctx        context.Context
	cancel     context.CancelFunc
	io         *compactSessionIO
	wake       chan struct{}
	busy       []bool
	due        []time.Time
	slotDue    []time.Time
	emptyDelay []time.Duration
	ready      chan compactAsyncResult
	wg         sync.WaitGroup
}

type compactAsyncResult struct {
	lane   int
	result compactFetched
}

func newCompactAsyncReaders(ctx context.Context, io *compactSessionIO, wake chan struct{}) *compactAsyncReaders {
	ctx, cancel := context.WithCancel(ctx)
	n := len(io.lanes)
	return &compactAsyncReaders{recoveries: make(chan struct{}, 2), ctx: ctx, cancel: cancel, io: io, wake: wake, busy: make([]bool, n), due: make([]time.Time, n), slotDue: make([]time.Time, n), emptyDelay: make([]time.Duration, n), ready: make(chan compactAsyncResult, cap(io.lanes))}
}

// End any outstanding quiet IDLE normally, without canceling its connection.
func (r *compactAsyncReaders) setQuietRead(quiet bool) <-chan struct{} {
	if !quiet || !r.io.tuning.interruptibleQuietNotifications {
		if r.quietStop != nil {
			close(r.quietStop)
			r.quietStop = nil
		}
		return nil
	}
	if r.quietStop == nil {
		r.quietStop = make(chan struct{})
	}
	return r.quietStop
}

// A long quiet wait still audits inventory before IDLE. Close the quiet
// epoch on any bulk transition even when loaded CONTROL notifications stay
// enabled; new readers then use the short watchdog.
func (r *compactAsyncReaders) notificationEpoch(active bool) (<-chan struct{}, bool) {
	longQuiet := active && r.io.tuning.longAuditedQuietNotifications && r.io.tuning.auditedQuietNotifications && r.io.tuning.interruptibleQuietNotifications && r.io.quietFastPath
	if r.longQuiet != longQuiet {
		r.setQuietRead(false)
		r.longQuiet = longQuiet
	}
	return r.setQuietRead(active), longQuiet
}

func (r *compactAsyncReaders) start(quiet ...bool) {
	quietActive := len(quiet) > 0 && quiet[0] && r.io.tuning.quietControlNotifications
	stopIdle, longQuiet := r.notificationEpoch(quietActive)
	if len(r.io.receipts) > v160.ReplaySpan-v160.MaxRecords {
		return
	}
	now := time.Now()
	page := min(max(1, r.io.tuning.readPage), max(1, (32<<20)/(len(r.io.lanes)*v160.MaxContainer)))
	for _, i := range r.io.pollOrder() {
		if r.busy[i] {
			continue
		}
		l := &r.io.lanes[i]
		if now.Before(r.due[i]) {
			cap := r.io.tuning.pollDataBackoff
			if i%2 == 0 {
				cap = r.io.tuning.pollControlBackoff
			}
			// Mailbox() is a decoder-owned immutable snapshot. A new EXISTS
			// observation may bypass a local timer; correctness remains with
			// readCompactRange, including UIDVALIDITY and ownership checks.
			if cap <= 0 || !l.reader.compactReadReady(l.in.folder, uint32(len(l.in.uids)+1)) {
				continue
			}
		}
		reader, folder, sequence, validity := l.reader, l.in.folder, uint32(len(l.in.uids)+1), l.in.validity
		probe := validity != 0 && sequence > 1 && !now.Before(r.slotDue[i]) && (sequence > uint32(folder.Type.OrdinaryLimit()) || i%2 == 1 && r.io.tuning.rotateBytes > 0)
		useNotifications := quietActive && i%2 == 0
		var notifications []compactIdleRead
		if useNotifications && (stopIdle == nil || !probe) {
			hold := 120 * time.Millisecond
			if stopIdle != nil {
				hold = 500 * time.Millisecond
			}
			// Do not rely on a queued EXISTS being flushed by entry into IDLE.
			// An audit and bounded watchdog also cover providers that coalesce
			// notifications, without changing ordinary cursor validation.
			if r.io.tuning.auditedQuietNotifications {
				hold = 25 * time.Millisecond
				if longQuiet {
					hold = 100 * time.Millisecond
				}
			}
			notifications = []compactIdleRead{{hold: hold, stop: stopIdle, audit: r.io.tuning.auditedQuietNotifications}}
		}
		r.busy[i] = true
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			old := reader.currentPipe()
			f := compactFetched{asyncReader: true}
			if sequence > uint32(folder.Type.Capacity()) {
				f.err = errCompactNotYetPublished
			} else {
				f.messages, f.err = reader.readCompactRange(r.ctx, folder, sequence, validity, v160.MaxContainer, true, page, notifications...)
			}
			if probe && errors.Is(f.err, errCompactNotYetPublished) {
				next := folder
				next.Slot = (next.Slot + 1) % 64
				exists, err := reader.compactSlotExists(r.ctx, next)
				if err != nil {
					f.err = err
				} else {
					f.successorChecked, f.successorExists = true, exists
					if exists && r.io.tuning.asyncRotation {
						msg, e := reader.readCompactMessage(r.ctx, next, 1, 0, v160.MaxContainer)
						if e == nil {
							f.successor = &msg
						} else if !errors.Is(e, errCompactNotYetPublished) && !definitelyAbsent(e) {
							f.err = e
						}
					}
				}
			}
			// Capacity is one result for every busy lane, so a stopped consumer
			// cannot leave a worker blocked on publication during shutdown.
			// A broken read has no uncertain provider mutation. Recover this
			// socket off the session owner, then repeat from the committed cursor.
			if r.io.roster != nil && r.ctx.Err() == nil && recoverableSocketError(f.err) {
				if e := r.recoverReader(reader, old); e == nil {
					f = compactFetched{asyncReader: true, err: errCompactNotYetPublished}
				} else {
					f.err = e
				}
			}
			r.ready <- compactAsyncResult{i, f}
			select {
			case r.wake <- struct{}{}:
			default:
			}
		}()
	}
}

func (r *compactAsyncReaders) consume(ctx context.Context, apply func([]v160.Frame) error) (bool, error) {
	results := make([]compactFetched, len(r.busy))
	present := make([]bool, len(r.busy))
	for draining := true; draining; {
		select {
		case item := <-r.ready:
			results[item.lane] = item.result
			present[item.lane] = true
			r.busy[item.lane] = false
			if item.result.successorChecked {
				r.slotDue[item.lane] = time.Now().Add(100 * time.Millisecond)
			}
			if len(item.result.messages) == 0 {
				delay := 2 * time.Millisecond
				cap := r.io.tuning.pollDataBackoff
				if item.lane%2 == 0 {
					cap = r.io.tuning.pollControlBackoff
				}
				if cap > delay && item.result.successor == nil && errors.Is(item.result.err, errCompactNotYetPublished) {
					delay = min(cap, max(delay, 2*r.emptyDelay[item.lane]))
				}
				r.emptyDelay[item.lane] = delay
				r.due[item.lane] = time.Now().Add(delay)
			} else {
				r.emptyDelay[item.lane] = 0
				r.due[item.lane] = time.Time{}
			}
		default:
			draining = false
		}
	}
	order := make([]int, 0, len(r.busy))
	for _, i := range r.io.pollOrder() {
		if present[i] {
			order = append(order, i)
		}
	}
	// No lane can start another fetch until this call returns. Rotation may
	// synchronously access the selected reader of a completed lane safely.
	return r.io.consumeRound(ctx, apply, order, results)
}

func (r *compactAsyncReaders) stop() { r.cancel(); r.wg.Wait() }

func (r *compactAsyncReaders) recoverReader(m *compactMailbox, failed *mailPipe) error {
	ctx, cancel := context.WithTimeout(r.ctx, 12*time.Second)
	defer cancel()
	failed.close()
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		select {
		case r.recoveries <- struct{}{}:
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		}
		if m.currentPipe() == failed {
			err = m.rebind(ctx, r.ctx, r.io.roster.configs[m.id], failed)
		} else {
			err = nil // A bearer migration already replaced this reader.
		}
		<-r.recoveries
		if err == nil || !recoverableSocketError(err) || attempt == 2 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(err, ctx.Err())
		case <-timer.C:
		}
	}
	return err
}
