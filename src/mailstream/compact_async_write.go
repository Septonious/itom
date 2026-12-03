package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"

	"itom.local/mailstream/v160"
)

// Independent bounded DATA publication jobs. The session owner performs all
// sequence/path allocation, completion accounting, and rotation. Workers own
// only the APPEND transaction on a busy lane. CONTROL has separate sockets.
type compactAsyncWriters struct {
	ctx     context.Context
	cancel  context.CancelFunc
	link    *compactApplicationLink
	ready   chan *compactPublishJob
	batches map[int][]compactApplicationWork
	retry   [][]compactApplicationWork
	wg      sync.WaitGroup
	limit   int
	class   int
	held    []compactApplicationWork
	heldAt  time.Time
}

func newCompactAsyncWriters(ctx context.Context, l *compactApplicationLink) *compactAsyncWriters {
	ctx, cancel := context.WithCancel(ctx)
	n := len(l.io.lanes) / 2
	if l.io.writerBusy == nil {
		l.io.writerBusy = make(map[int]compactWriterWork, n)
	}
	if l.io.publishing == nil {
		l.io.publishing = make(map[uint64]compactActiveAppend)
	}
	return &compactAsyncWriters{ctx: ctx, cancel: cancel, link: l, ready: make(chan *compactPublishJob, cap(l.io.lanes)/2), batches: make(map[int][]compactApplicationWork, n), limit: min(n, max(1, l.io.tuning.bulkPaths)), class: 2}
}

func (w *compactAsyncWriters) collect() (bool, error) {
	progress := false
	for {
		select {
		case j := <-w.ready:
			batch := w.batches[j.lane]
			delete(w.batches, j.lane)
			delete(w.link.io.writerBusy, j.lane)
			err := w.link.completePublication(j)
			if errors.Is(err, v160.ErrCapacity) {
				if j.reopened {
					for i := range batch {
						batch[i].reopened = true
					}
				}
				w.retry = append(w.retry, batch)
				continue
			}
			if err != nil {
				return progress, err
			}
			for _, b := range batch {
				w.link.finished(b.seq)
			}
			progress = true
		default:
			return progress, nil
		}
	}
}

func (w *compactAsyncWriters) submit(ctx context.Context, lookahead **compactApplicationWork) (bool, error) {
	progress := false
	limit := w.limit
	if w.class == 2 && w.link.io.tuning.reserveInteractive {
		limit = min(limit, max(1, len(w.link.io.lanes)/2-1))
	}
	for n := 0; n < limit && len(w.batches) < limit; n++ {
		var batch []compactApplicationWork
		if len(w.retry) > 0 {
			batch = w.retry[0]
			w.retry[0] = nil
			w.retry = w.retry[1:]
		} else if w.class == 2 && w.link.io.tuning.bulkCoalesce > 0 {
			if len(w.held) == 0 {
				w.heldAt = time.Now()
			}
			batch = w.link.fillBatch(w.class, w.held, lookahead)
			limit, records := w.link.batchLimits(w.class)
			// Never wait on a full container or block the session owner.
			if len(batch) > 0 && len(batch) < records && *lookahead == nil && compactBatchSize(batch) < limit*3/4 && time.Since(w.heldAt) < w.link.io.tuning.bulkCoalesce {
				w.held = batch
				break
			}
			w.held = nil
		} else {
			batch = w.link.nextBatch(w.class, lookahead)
		}
		if len(batch) == 0 {
			break
		}
		j, err := w.link.preparePublication(ctx, batch, nil)
		if errors.Is(err, v160.ErrCapacity) {
			w.retry = append(w.retry, batch)
			break
		}
		if err != nil {
			return progress, err
		}
		if j == nil {
			for _, b := range batch {
				w.link.finished(b.seq)
			}
			continue
		}
		for _, record := range j.active {
			w.link.io.publishing[record.seq] = compactActiveAppend{repair: w.link.io.pending[record.seq].attempts > 0}
		}
		w.link.io.writerBusy[j.lane] = compactWriterApplication
		j.path.publicationClass = w.class
		w.batches[j.lane] = batch
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.publish(j)
			w.ready <- j
			select {
			case w.link.wake <- struct{}{}:
			default:
			}
		}()
		progress = true
	}
	return progress, nil
}

// A failed writer can be replaced in the same session if the mailbox owner
// proved that no APPEND started. The registry retains every uncertain write.
func (w *compactAsyncWriters) publish(j *compactPublishJob) {
	writer := j.path.writer
	failed := writer.currentPipe()
	w.link.executePublication(w.ctx, j)
	if j.err == nil || len(j.res) != 0 || !recoverableSocketError(j.err) || w.ctx.Err() != nil {
		return
	}
	roster := w.link.io.roster
	if roster == nil {
		return
	}
	for _, work := range j.active {
		if work.reopened {
			return // One socket recovery per queued publication.
		}
	}
	failed.close()
	if err := writer.rebind(w.ctx, w.ctx, roster.configs[writer.id], failed); err != nil {
		j.err = errors.Join(j.err, err)
		return
	}
	j.reopened, j.err = true, v160.ErrCapacity
}

func (w *compactAsyncWriters) stop() { w.cancel(); w.wg.Wait() }
