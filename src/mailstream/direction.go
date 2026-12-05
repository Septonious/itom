package mailstream

import (
	"errors"
	"time"

	"itom.local/mailstream/v160"
)

// One owner per sending endpoint. The receiver's authenticated stream WINDOW
// updates supply the only bytes used to compare service rates across trials.
type directionCapacity struct {
	pressured                         int
	grantDemandUntil                  time.Time
	slowSamples                       int
	stalled                           int
	cellular                          bool
	limit, maximum                    int
	consumed, previous                uint64
	start, holdUntil                  time.Time
	backlogged                        time.Duration
	sampled                           time.Time
	worst                             time.Duration
	observations                      int
	delayBuckets                      [4]int
	referenceRate                     float64
	referenceTail                     time.Duration
	trial                             bool
	corroboratedBackoff               bool
	localQueueLimited                 bool
	restoreTrial                      bool
	flightOwnsBackoff, homeQueueOwner bool
	stableRestore                     bool
	restoreReference, restoreObserved directionRestoreEvidence
}

// Use complete, consecutive receiver-progress windows at the same worker
// count, rather than a single noisy reference. No extra probes are emitted.
const directionRestoreWindows = 3

type directionRestoreSample struct {
	rate          float64
	tail          time.Duration
	slow, samples int
}
type directionRestoreEvidence struct {
	windows              [directionRestoreWindows]directionRestoreSample
	count, next, workers int
}

func (e *directionRestoreEvidence) add(workers int, s directionRestoreSample) {
	if e.workers != workers {
		*e = directionRestoreEvidence{workers: workers}
	}
	e.windows[e.next] = s
	e.next = (e.next + 1) % len(e.windows)
	e.count = min(e.count+1, len(e.windows))
}
func (e *directionRestoreEvidence) summary() (rate float64, tail time.Duration, slow float64) {
	var bad, total int
	for i := 0; i < e.count; i++ {
		s := e.windows[i]
		rate += s.rate
		tail = max(tail, s.tail)
		bad += s.slow
		total += s.samples
	}
	if e.count > 0 {
		rate /= float64(e.count)
	}
	if total > 0 {
		slow = float64(bad) / float64(total)
	}
	return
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
		switch {
		case delay <= 100*time.Millisecond:
			d.delayBuckets[0]++
		case delay <= 200*time.Millisecond:
			d.delayBuckets[1]++
		case delay <= 300*time.Millisecond:
			d.delayBuckets[2]++
		default:
			d.delayBuckets[3]++
		}
		if delay > 300*time.Millisecond {
			d.slowSamples++
		}
		d.worst = max(d.worst, delay)
	}
}

func (d *directionCapacity) update(now time.Time, consumed uint64, demand bool) (CompactDirectionWindow, bool) {
	d.consumed = consumed
	if d.start.IsZero() {
		d.start, d.sampled, d.previous = now, now, consumed
		return CompactDirectionWindow{}, false
	}
	if demand {
		d.backlogged += now.Sub(d.sampled)
	}
	d.sampled = now
	elapsed := now.Sub(d.start)
	if elapsed < time.Second {
		return CompactDirectionWindow{}, false
	}
	rate := float64(consumed-d.previous) / elapsed.Seconds()
	busy := d.backlogged >= elapsed/2
	window := CompactDirectionWindow{
		AtUS: now.UnixMicro(), MonoUS: now.Sub(compactTraceOrigin).Microseconds(),
		ElapsedUS: elapsed.Microseconds(), BackloggedUS: d.backlogged.Microseconds(),
		PeerConsumedDelta: consumed - d.previous, RateBytesPerSecond: rate,
		DelaySamples: d.observations, DelayMaxUS: d.worst.Microseconds(), DelayBuckets: d.delayBuckets,
		SlowSamples: d.slowSamples, WorkerBefore: d.limit, WorkerMaximum: d.maximum,
		TrialBefore: d.trial, HoldBeforeUS: max(0, d.holdUntil.Sub(now).Microseconds()),
		Cellular: d.cellular, WorkerAction: "unchanged",
	}
	switch {
	case !busy:
		window.BlockReason = "insufficient_backlog"
	case rate <= 0:
		window.BlockReason = "no_receiver_progress"
	case d.observations == 0:
		window.BlockReason = "no_delay_samples"
	case d.worst > 200*time.Millisecond:
		window.BlockReason = "delay_above_200ms"
	case d.limit != d.maximum:
		window.BlockReason = "workers_below_maximum"
	default:
		window.BlockReason = "awaiting_second_window"
	}
	if busy && rate > 0 && d.observations > 0 && d.worst <= 200*time.Millisecond && d.limit == d.maximum {
		d.pressured++
		if d.pressured >= 2 {
			d.grantDemandUntil = now.Add(2 * time.Second)
			window.BlockReason = "eligible"
		}
	} else {
		d.pressured = 0
	}
	if busy && rate == 0 {
		d.stalled++
	} else {
		d.stalled = 0
	}
	restoreSample := directionRestoreSample{rate: rate, tail: d.worst, slow: d.slowSamples, samples: d.observations}
	stableEvidence := d.stableRestore && d.corroboratedBackoff && !d.cellular && busy && !d.localQueueLimited && d.observations > 0 && rate > 0 && d.worst < 750*time.Millisecond
	if d.stableRestore && !d.restoreTrial {
		if stableEvidence && !d.trial {
			d.restoreReference.add(d.limit, restoreSample)
		} else {
			d.restoreReference = directionRestoreEvidence{}
		}
	}
	switch {
	case d.restoreTrial && d.stableRestore:
		if !stableEvidence {
			d.limit = max(1, d.limit-1)
			window.WorkerAction = "restore_rejected"
			d.restoreTrial = false
		} else {
			d.restoreObserved.add(d.limit, restoreSample)
			window.WorkerAction = "restore_observed"
			if d.restoreObserved.count >= directionRestoreWindows {
				baseRate, baseTail, baseSlow := d.restoreReference.summary()
				trialRate, trialTail, trialSlow := d.restoreObserved.summary()
				if trialRate <= baseRate*1.05 || trialTail > baseTail+15*time.Millisecond || trialSlow > baseSlow+.03 {
					d.limit = max(1, d.limit-1)
					window.WorkerAction = "restore_rejected"
				} else {
					window.WorkerAction = "restore_accepted"
				}
				d.restoreTrial = false
			}
		}
		if !d.restoreTrial {
			d.restoreReference, d.restoreObserved = directionRestoreEvidence{}, directionRestoreEvidence{}
			d.holdUntil = now.Add(3 * time.Second)
		}
	case d.restoreTrial:
		// Reopen only an already granted worker, and only retain the step
		// when independently authenticated progress improves without a worse
		// local queue or materially higher receipt tail. This is not a grant
		// expansion: the original 200ms grant gate above remains unchanged.
		if !busy || d.localQueueLimited || d.observations == 0 || rate <= d.referenceRate*1.05 || d.worst > d.referenceTail+15*time.Millisecond {
			d.limit = max(1, d.limit-1)
			window.WorkerAction = "restore_rejected"
		} else {
			window.WorkerAction = "restore_accepted"
		}
		d.restoreTrial = false
		d.holdUntil = now.Add(3 * time.Second)
	case d.trial:
		if !busy || d.observations == 0 || rate <= d.referenceRate*1.05 || d.worst > min(200*time.Millisecond, d.referenceTail+15*time.Millisecond) {
			d.limit = max(1, d.limit-1)
			d.holdUntil = now.Add(2 * time.Second)
			window.WorkerAction = "trial_rejected"
		} else {
			window.WorkerAction = "trial_accepted"
		}
		d.trial = false
	case busy && (d.stalled >= 2 || (d.slowSamples >= 3 && 2*d.slowSamples >= d.observations)):
		// Small-record receipt delays include provider visibility and the
		// remote sender's backlog. For an unconstrained desktop, require the
		// existing independent local delivery-queue guard before treating an
		// ordinary control tail as proof that fewer DATA workers are needed.
		// Hard stalls, severe delay and cellular use the original backoff.
		if d.corroboratedBackoff && !d.cellular && d.stalled < 2 && d.worst < 750*time.Millisecond && (!d.localQueueLimited || d.flightOwnsBackoff && d.homeQueueOwner) {
			window.WorkerAction = "uncorroborated_delay"
			// The desktop delivery window already reduced physical flight
			// using both independent DATA and CONTROL delay signals. Do not
			// simultaneously reduce the writer count for the same event.
			if d.localQueueLimited {
				window.WorkerAction = "flight_guard_backoff"
			}
		} else {
			d.limit = max(1, d.limit-1)
			d.holdUntil = now.Add(time.Second)
			window.WorkerAction = "backoff"
		}
	case d.corroboratedBackoff && !d.cellular && busy && !d.localQueueLimited && d.observations > 0 && d.worst < 350*time.Millisecond && rate > 0 && !now.Before(d.holdUntil) && d.limit < d.maximum && (!d.stableRestore || d.restoreReference.count >= directionRestoreWindows):
		d.restoreObserved = directionRestoreEvidence{}
		d.referenceRate, d.referenceTail, d.restoreTrial = rate, d.worst, true
		d.limit++
		window.WorkerAction = "restore_started"
	case busy && d.observations > 0 && d.worst <= 200*time.Millisecond && rate > 0 && !now.Before(d.holdUntil) && d.limit < d.maximum:
		d.referenceRate, d.referenceTail, d.trial = rate, d.worst, true
		d.limit++
		window.WorkerAction = "trial_started"
	}
	d.start, d.previous, d.backlogged = now, consumed, 0
	window.WorkerAfter, window.Pressure, window.Stalled = d.limit, d.pressured, d.stalled
	window.TrialAfter = d.trial
	window.GrantDemandRemainingUS = max(0, d.grantDemandUntil.Sub(now).Microseconds())
	d.observations, d.worst, d.slowSamples = 0, 0, 0
	d.delayBuckets = [4]int{}
	return window, true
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
	l.capacity.corroboratedBackoff = l.io.tuning.desktopCorroboratedBackoff
	l.capacity.stableRestore = l.io.tuning.desktopStableRestore
	l.capacity.flightOwnsBackoff = l.io.tuning.desktopFlightOwnsBackoff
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
		// Inspect queued, held, retry and in-flight work before admitting any
		// experimental small record or reader command.
		bulk := writers[compactBulkClass]
		l.updateQuietPolicy(s.mobileBearer.Load(), bulk.waitingBytes(next[compactBulkClass]) > 0 || len(bulk.batches) > 0, time.Now())
		readers.start(l.quietReadNotifications(s.mobileBearer.Load(), time.Now()))
		did, err = l.probes.step(ctx, l.io)
		if err != nil {
			return err
		}
		progress = progress || did
		if l.io.fastPolicy(l.io.tuning.priorityReceiptIsolation) && len(l.io.acks) == 0 {
			writers[compactEstablishedClass].limit = l.responseWriterLimit(n)
			did, err = writers[compactEstablishedClass].submit(ctx, &next[compactEstablishedClass])
			if err != nil {
				return err
			}
			progress = progress || did
		}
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
		// A TLS fragment waiting behind a tagged APPEND is common in light
		// traffic. Require a container of queued work before resizing for load.
		waiting := bulk.waitingBytes(next[2])
		if waiting > 0 || len(bulk.batches) > 0 {
			l.lastBulkActivity = time.Now()
		}
		demand := waiting >= int64(l.bulkBodyLimit())
		if cellular := s.mobileBearer.Load(); cellular != l.capacity.cellular {
			// A bearer change invalidates both the bandwidth trial and its delay
			// baseline. Keep the existing grant and stream ownership intact.
			limit := l.capacity.maximum
			if cellular {
				limit = min(4, limit)
			}
			l.capacity = directionCapacity{cellular: cellular, maximum: l.capacity.maximum, limit: limit, corroboratedBackoff: l.io.tuning.desktopCorroboratedBackoff, stableRestore: l.io.tuning.desktopStableRestore, flightOwnsBackoff: l.io.tuning.desktopFlightOwnsBackoff}
		}
		now := time.Now()
		if l.capacity.corroboratedBackoff && !l.capacity.cellular && now.Sub(l.capacity.start) >= time.Second {
			// Read Session-owned flight evidence only at a controller boundary.
			s.mu.Lock()
			l.capacity.homeQueueOwner = s.delivery.boundedHomePacing && !s.delivery.mobile.enabled
			l.capacity.localQueueLimited = !l.capacity.homeQueueOwner || s.delivery.homeAllowance(now) < desktopDeliveryWindow
			s.mu.Unlock()
		}
		if window, sampled := l.capacity.update(now, s.peerConsumedBytes.Load(), demand); sampled {
			window.WaitingBytes = waiting
			l.directionWindows.add(window)
		}
		bulk.limit = l.capacity.limit
		// Isolated small DATA uses ordinary CONTROL slots, leaving the recovery
		// reserve intact. Keep other CONTROL writers available for credit and ACKs.
		writers[1].limit = max(1, n/2)
		if l.io.fastPolicy(l.io.tuning.setupOnControl) && !l.capacity.cellular {
			writers[1].limit = min(2, writers[1].limit)
		}
		writers[3].limit = l.responseWriterLimit(n)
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

func (l *compactApplicationLink) responseWriterLimit(n int) int {
	limit := min(l.io.responsePartition()/2, n)
	if l.io.fastPolicy(l.io.tuning.applicationPipeline) && !l.capacity.cellular && n >= 6 {
		limit = min(n, 2*limit)
	}
	return limit
}

// Quiet notification reads do not occupy a writer or delay a bulk reader.
// A carrier that becomes busy may have at most the bounded existing IDLE
// command outstanding on each CONTROL reader; new reads poll normally.
func (l *compactApplicationLink) quietReadNotifications(cellular bool, now time.Time) bool {
	if !l.io.tuning.quietControlNotifications || cellular || l.io.tuning.reference != nil {
		return false
	}
	// CONTROL receives may remain notification-driven during desktop bulk,
	// independently of speculative application publication. Require the
	// audited entry and interruptible epoch, and never enable DATA IDLE.
	if l.io.tuning.loadedControlNotifications && l.io.tuning.auditedQuietNotifications && l.io.tuning.interruptibleQuietNotifications {
		return true
	}
	return l.bufferedBulk.Load() == 0 && now.Sub(l.lastBulkActivity) >= time.Second
}

func (l *compactApplicationLink) updateQuietPolicy(cellular, bulk bool, now time.Time) {
	if bulk || l.bufferedBulk.Load() > 0 {
		l.lastBulkActivity = now
	}
	l.io.desktopControlPath = !cellular && l.io.tuning.reference == nil
	l.io.quietFastPath = !cellular && l.io.tuning.reference == nil && now.Sub(l.lastBulkActivity) >= time.Second && l.bufferedBulk.Load() == 0
}
