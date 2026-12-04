package mailstream

import (
	"errors"
	"time"

	"itom.local/mailstream/v160"
)

// One owner per sending endpoint. The receiver's authenticated stream WINDOW
// updates supply the only bytes used to compare service rates across trials.
type directionCapacity struct {
	pressured          int
	grantDemandUntil   time.Time
	slowSamples        int
	stalled            int
	cellular           bool
	limit, maximum     int
	consumed, previous uint64
	start, holdUntil   time.Time
	backlogged         time.Duration
	sampled            time.Time
	worst              time.Duration
	observations       int
	referenceRate      float64
	referenceTail      time.Duration
	trial              bool
}

// Bulk demand is measured in bytes that have not obtained a writer. Some
// records have been pulled out of the channel and retained for the next turn.
func (w *compactAsyncWriters) waitingBytes(next *compactApplicationWork) int64 {
	total := w.link.bufferedBulk.Load() + int64(compactBatchSize(w.held))
	if next != nil {
		total += int64(len(next.wire))
	}
	for _, batch := range w.retry {
		total += int64(compactBatchSize(batch))
	}
	return total
}

func (d *directionCapacity) observeDelay(delay time.Duration) {
	if delay > 0 {
		d.observations++
		if delay > 300*time.Millisecond {
			d.slowSamples++
		}
		d.worst = max(d.worst, delay)
	}
}

func (d *directionCapacity) update(now time.Time, consumed uint64, demand bool) {
	d.consumed = consumed
	if d.start.IsZero() {
		d.start, d.sampled, d.previous = now, now, consumed
		return
	}
	if demand {
		d.backlogged += now.Sub(d.sampled)
	}
	d.sampled = now
	elapsed := now.Sub(d.start)
	if elapsed < time.Second {
		return
	}
	rate := float64(consumed-d.previous) / elapsed.Seconds()
	busy := d.backlogged >= elapsed/2
	if busy && rate > 0 && d.observations > 0 && d.worst <= 200*time.Millisecond && d.limit == d.maximum {
		d.pressured++
		if d.pressured >= 2 {
			d.grantDemandUntil = now.Add(2 * time.Second)
		}
	} else {
		d.pressured = 0
	}
	if busy && rate == 0 {
		d.stalled++
	} else {
		d.stalled = 0
	}
	switch {
	case d.trial:
		if !busy || d.observations == 0 || rate <= d.referenceRate*1.05 || d.worst > min(200*time.Millisecond, d.referenceTail+15*time.Millisecond) {
			d.limit = max(1, d.limit-1)
			d.holdUntil = now.Add(2 * time.Second)
		}
		d.trial = false
	case busy && (d.stalled >= 2 || (d.slowSamples >= 3 && 2*d.slowSamples >= d.observations)):
		d.limit = max(1, d.limit-1)
		d.holdUntil = now.Add(time.Second)
	case busy && d.observations > 0 && d.worst <= 200*time.Millisecond && rate > 0 && !now.Before(d.holdUntil) && d.limit < d.maximum:
		d.referenceRate, d.referenceTail, d.trial = rate, d.worst, true
		d.limit++
	}
	d.start, d.previous, d.backlogged = now, consumed, 0
	d.observations, d.worst, d.slowSamples = 0, 0, 0
}

// Completion and authenticated feedback are serviced before admitting work.
// A full DATA queue cannot delay the read owner or hold a control APPEND lock.
func (l *compactApplicationLink) serveDirection(s *Session, apply func([]v160.Frame) error) error {
	ctx := s.ctx
	if r := l.io.roster; r != nil {
		defer r.stop()
	}
	readers := newCompactAsyncReaders(ctx, l.io, l.wake)
	defer readers.stop()
	l.io.maintenance = newCompactAsyncMaintenance(ctx, l.io, l.wake)
	defer l.io.maintenance.stop()
	l.io.asyncControl = newCompactAsyncControl(ctx, l.io, l.wake)
	defer l.io.asyncControl.stop()
	var writers [compactClassCount]*compactAsyncWriters
	var next [compactClassCount]*compactApplicationWork
	for class := range writers {
		w := newCompactAsyncWriters(ctx, l)
		w.class = class
		writers[class] = w
		defer w.stop()
	}
	l.io.onSmallDelay = l.capacity.observeDelay
	n := len(l.io.lanes) / 2
	l.capacity.maximum = max(1, n)
	l.capacity.limit = l.capacity.maximum
	// result channels are bounded by max lanes, even if admission later expands.
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.closed:
			return ErrClosed
		default:
		}
		progress, err := l.io.maintenance.collect()
		if err != nil {
			return err
		}
		l.io.maintenance.recoverDataWriters(time.Now())
		did, err := l.io.asyncControl.collect()
		if err != nil {
			return err
		}
		progress = progress || did
		for _, w := range writers {
			did, err = w.collect()
			if err != nil {
				return err
			}
			progress = progress || did
		}
		did, err = readers.consume(ctx, apply)
		if err != nil {
			return err
		}
		progress = progress || did
		readers.start()
		did, err = l.probes.step(ctx, l.io)
		if err != nil {
			return err
		}
		progress = progress || did
		// Give a newly received same-account reply the first chance at its
		// pinned writer. Receipts may choose any remaining control role.
		if err := l.io.flush(ctx); err != nil && !errors.Is(err, v160.ErrCapacity) {
			return err
		}
		for seq, p := range l.io.pending {
			if !l.io.channel.HasPending(seq) {
				if p.attempts > 0 {
					l.io.lanes[p.lane].flight -= p.bytes
				}
				delete(l.io.pending, seq)
			}
		}
		if roster := l.io.roster; roster != nil {
			grew, err := roster.advance(s, l.io, time.Now().Before(l.capacity.grantDemandUntil))
			if err != nil {
				return err
			}
			if grew {
				readers.busy = append(readers.busy, false, false)
				readers.due = append(readers.due, time.Time{}, time.Time{})
				readers.slotDue = append(readers.slotDue, time.Time{}, time.Time{})
				readers.emptyDelay = append(readers.emptyDelay, 0, 0)
				n = len(l.io.lanes) / 2
				l.capacity.maximum = max(1, n)
			}
		}
		bulk := writers[2]
		// A TLS fragment waiting behind a tagged APPEND is common in light
		// traffic. Require a container of queued work before resizing for load.
		demand := bulk.waitingBytes(next[2]) >= int64(l.bulkBodyLimit())
		if cellular := s.mobileBearer.Load(); cellular != l.capacity.cellular {
			// A bearer change invalidates both the bandwidth trial and its delay
			// baseline. Keep the existing grant and stream ownership intact.
			limit := l.capacity.maximum
			if cellular {
				limit = min(4, limit)
			}
			l.capacity = directionCapacity{cellular: cellular, maximum: l.capacity.maximum, limit: limit}
		}
		l.capacity.update(time.Now(), s.peerConsumedBytes.Load(), demand)
		bulk.limit = l.capacity.limit
		// Isolated small DATA uses ordinary CONTROL slots, leaving the recovery
		// reserve intact. Keep other CONTROL writers available for credit and ACKs.
		writers[1].limit = max(1, n/2)
		writers[3].limit = min(2, n)
		writers[compactFeedbackClass].limit = min(2, n)
		for _, class := range [...]int{compactEstablishedClass, compactFeedbackClass, compactControlClass, compactSetupClass, compactBulkClass} {
			did, err = writers[class].submit(ctx, &next[class])
			if err != nil {
				return err
			}
			progress = progress || did
		}
		l.updateSnapshot()
		if !progress {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-l.closed:
				return ErrClosed
			case <-l.wake:
			case <-tick.C:
			}
		}
	}
}
