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
	batches map[*compactPublishJob][]compactApplicationWork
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
	return &compactAsyncWriters{ctx: ctx, cancel: cancel, link: l, ready: make(chan *compactPublishJob, cap(l.io.lanes)), batches: make(map[*compactPublishJob][]compactApplicationWork, n), limit: min(n, max(1, l.io.tuning.bulkPaths)), class: 2}
}

func (w *compactAsyncWriters) collect() (bool, error) {
	progress := false
	for {
		select {
		case j := <-w.ready:
			batch := w.batches[j]
			delete(w.batches, j)
			w.link.io.releasePublicationWriter(j.lane, j.pipeline)
			err := w.link.completePublication(j)
			if errors.Is(err, v160.ErrCapacity) {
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
			w.link.io.publishing[record.seq] = compactActiveAppend{repair: w.link.io.pending[record.seq].attempts > 0, hedged: w.link.io.pending[record.seq].hedged}
		}
		j.pipeline = w.link.io.pipelineEligible(j.lane, j.body)
		w.link.io.claimPublicationWriter(j.lane, compactWriterApplication, j.pipeline)
		j.path.publicationClass = w.class
		w.batches[j] = batch
		if err := w.link.tryInteractiveHedge(ctx, j); err != nil {
			return progress, err
		}
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.link.executePublication(w.ctx, j)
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

func (w *compactAsyncWriters) stop() { w.cancel(); w.wg.Wait() }
