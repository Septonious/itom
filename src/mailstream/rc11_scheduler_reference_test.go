package mailstream

import (
	"errors"
	"itom.local/mailstream/v160"
	"time"
)

// Historical comparison path, compiled only into the local test binary.
func runReference(l *compactApplicationLink, s *Session, apply func([]v160.Frame) error) {
	ctx := s.ctx
	if l.io.tuning.warmSlots {
		if err := l.io.prepareInitialSlots(ctx); err != nil {
			s.fail(err)
			return
		}
	}
	var deferred [3][]compactApplicationWork
	var bulkDeferred [][]compactApplicationWork
	var lookahead [3]*compactApplicationWork
	var writers *compactAsyncWriters
	if l.io.tuning.asyncWrite {
		writers = newCompactAsyncWriters(ctx, l)
		defer writers.stop()
	}
	if l.io.tuning.asyncRotation {
		l.io.maintenance = newCompactAsyncMaintenance(ctx, l.io, l.wake)
		defer l.io.maintenance.stop()
	}
	var controlWriters, interactiveWriters *compactAsyncWriters
	if l.io.tuning.asyncControl {
		l.io.asyncControl = newCompactAsyncControl(ctx, l.io, l.wake)
		defer l.io.asyncControl.stop()
		controlWriters = newCompactAsyncWriters(ctx, l)
		controlWriters.class = 0
		defer controlWriters.stop()
		interactiveWriters = newCompactAsyncWriters(ctx, l)
		interactiveWriters.class = 1
		defer interactiveWriters.stop()
	}
	var readers *compactAsyncReaders
	if l.io.tuning.asyncRead {
		readers = newCompactAsyncReaders(ctx, l.io, l.wake)
		defer readers.stop()
	}
	for {
		l.updateSnapshot()
		select {
		case <-ctx.Done():
			return
		case <-l.closed:
			s.fail(ErrClosed)
			return
		default:
		}
		if readers != nil {
			readers.start()
		}
		progress := false
		if l.io.maintenance != nil {
			did, err := l.io.maintenance.collect()
			if err != nil {
				s.fail(err)
				return
			}
			progress = progress || did
		}
		if l.io.asyncControl != nil {
			did, err := l.io.asyncControl.collect()
			if err != nil {
				s.fail(err)
				return
			}
			progress = progress || did
			for _, w := range []*compactAsyncWriters{controlWriters, interactiveWriters} {
				did, err := w.collect()
				if err != nil {
					s.fail(err)
					return
				}
				progress = progress || did
			}
		}
		probeProgress, probeErr := l.probes.step(ctx, l.io)
		progress = progress || probeProgress
		if probeErr != nil {
			s.fail(probeErr)
			return
		}
		if writers != nil {
			did, err := writers.collect()
			if err != nil {
				s.fail(err)
				return
			}
			progress = progress || did
		}
		var readOrder []int
		var fetched []compactFetched
		// Bound each class's turn so sustained tiny control records cannot
		// indefinitely starve bulk or delay incoming receipts.
		for class := range lookahead {
			if class < 2 && controlWriters != nil {
				w := controlWriters
				if class == 1 {
					w = interactiveWriters
				}
				did, err := w.submit(ctx, &lookahead[class])
				if err != nil {
					s.fail(err)
					return
				}
				progress = progress || did
				continue
			}
			if class == 2 && writers != nil {
				did, err := writers.submit(ctx, &lookahead[class])
				if err != nil {
					s.fail(err)
					return
				}
				progress = progress || did
				continue
			}
			if class == 2 && l.io.tuning.bulkPaths > 1 {
				// Keep a single bounded round of deferred work; never grow a
				// second unbounded queue behind the existing application queues.
				n := min(l.io.tuning.bulkPaths, len(l.io.lanes)/2)
				batches := bulkDeferred
				for len(batches) < n {
					batch := l.nextBatch(class, &lookahead[class])
					if len(batch) == 0 {
						break
					}
					batches = append(batches, batch)
				}
				var did bool
				var err error
				bulkDeferred, did, readOrder, fetched, err = l.publishRound(ctx, batches)
				if err != nil {
					s.fail(err)
					return
				}
				progress = progress || did
				continue
			}
			turns := 4
			if class == 2 {
				turns = 1
			}
			for range turns {
				batch := deferred[class]
				if len(batch) == 0 {
					batch = l.nextBatch(class, &lookahead[class])
					if len(batch) == 0 {
						break
					}
				}
				err := l.publish(ctx, batch)
				if errors.Is(err, v160.ErrCapacity) {
					deferred[class] = batch
					break
				}
				deferred[class] = nil
				for _, w := range batch {
					l.finished(w.seq)
				}
				if err != nil {
					s.fail(err)
					return
				}
				progress = true
			}
		}
		// Application terminal transitions may abandon a record without a
		// receipt. Its physical bytes remain charged until audited cleanup.
		for seq, p := range l.io.pending {
			if !l.io.channel.HasPending(seq) {
				if p.attempts > 0 {
					l.io.lanes[p.lane].flight -= p.bytes
				}
				delete(l.io.pending, seq)
			}
		}
		var read bool
		var err error
		if readers != nil {
			read, err = readers.consume(ctx, apply)
		} else if fetched != nil {
			read, err = l.io.consumeRound(ctx, apply, readOrder, fetched)
		} else {
			read, err = l.io.poll(ctx, apply)
		}
		if err != nil {
			if ctx.Err() == nil {
				s.fail(err)
			}
			return
		}
		if progress || read {
			continue
		}
		timer := time.NewTimer(2 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-l.closed:
			timer.Stop()
			s.fail(ErrClosed)
			return
		case <-l.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}
