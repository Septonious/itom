package mailstream

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"itom.local/mailstream/v160"
)

// compactApplicationLink attaches the existing TCP multiplexor to the new
// provider carrier. Queues contain immutable compact ciphertext only; the
// legacy header, shared control namespace and legacy storage frames are not
// sent over this path. The single carrier owner dispatches authenticated frames
// and receipts directly to the multiplexor, not through the old replay cache.
type compactApplicationLink struct {
	io            *compactSessionIO
	mu            sync.Mutex
	queued        map[uint64]bool
	work          [3]chan compactApplicationWork // control, small interactive DATA, bulk DATA
	wake          chan struct{}
	closed        chan struct{}
	finishedRun   chan struct{}
	once          sync.Once
	probes        *compactProbes
	snapshot      atomic.Pointer[MailSnapshot]
	snapshotAt    time.Time
	traceRejected [3]atomic.Uint64
	traceAt       time.Time
	lastTrace     atomic.Pointer[CompactTraceSnapshot]
}

type compactApplicationWork struct {
	seq        uint64
	wire       []byte
	class      int
	queuedAt   time.Time
	probeKind  string
	probeToken uint64
}

func newCompactApplicationSession(ctx context.Context, io *compactSessionIO, dial func(context.Context, string, string) (net.Conn, error)) (*Session, *compactApplicationLink, error) {
	if io == nil || io.closed || io.candidate.phase != compactActive {
		return nil, nil, v160.ErrState
	}
	link := &compactApplicationLink{probes: newCompactProbes(), io: io, queued: make(map[uint64]bool), wake: make(chan struct{}, 1), closed: make(chan struct{}), finishedRun: make(chan struct{})}
	link.work[0], link.work[1], link.work[2] = make(chan compactApplicationWork, 128), make(chan compactApplicationWork, 64), make(chan compactApplicationWork, 256)
	// The internal diagnostic identifier is not published on the wire.
	var id SessionID
	binary.BigEndian.PutUint32(id[:4], uint32(io.candidate.lease.Key.Session))
	cipher := &cipherPair{id: id, compact: io.channel}
	return newSession(ctx, link, cipher, !io.candidate.owner.client, dial), link, nil
}

func (l *compactApplicationLink) Send(context.Context, []byte, bool) error { return ErrProtocol }
func (l *compactApplicationLink) Receive() <-chan []byte                   { return nil }
func (l *compactApplicationLink) Attach(context.Context, SessionID) error  { return ErrProtocol }

func (l *compactApplicationLink) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *compactApplicationLink) sendRecord(ctx context.Context, wire []byte, data, priority bool, probeKind string, probeToken uint64) error {
	if len(wire) <= v160.RecordOverhead || len(wire) > v160.MaxRecord {
		return ErrProtocol
	}
	seq := binary.BigEndian.Uint64(wire[:8])
	if !l.io.channel.HasPending(seq) {
		return nil // receipt/terminal transition raced the dispatcher
	}
	class := 0
	if data {
		if priority {
			class = 1
		} else {
			class = 2
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.queued[seq] {
		l.traceRejected[class].Add(1)
		return ErrCapacity
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.closed:
		return ErrClosed
	case l.work[class] <- compactApplicationWork{seq: seq, wire: wire, class: class, queuedAt: time.Now(), probeKind: probeKind, probeToken: probeToken}:
		l.queued[seq] = true
		select {
		case l.wake <- struct{}{}:
		default:
		}
		return nil
	default:
		l.traceRejected[class].Add(1)
		return ErrCapacity
	}
}

func (l *compactApplicationLink) finished(seq uint64) {
	l.mu.Lock()
	delete(l.queued, seq)
	l.mu.Unlock()
}

// Bulk batches contain only ready immutable records. No timer delays a small
// record, and a physical APPEND is never treated as peer delivery. Cap bodies
// below the physical-account byte budget of a full DATA slot.
const compactBulkBodyLimit = 128 << 10
const compactBulkRecords = 8

func (l *compactApplicationLink) bulkBodyLimit() int {
	if l.io.tuning.bulkBody > 0 {
		return min(l.io.tuning.bulkBody, v160.MaxContainer)
	}
	return compactBulkBodyLimit
}

// A bounded round prepares on the session owner, executes physical APPENDs
// on distinct account-owned DATA writers, then commits path statistics on
// the session owner. No receive/rotation/replay state is mutated by workers.
type compactPublishJob struct {
	active   []compactApplicationWork
	feedback []uint64
	lane     int
	body     []byte
	recovery bool
	started  time.Time
	timing   compactAppendTiming
	res      []v160.Reservation
	err      error
}

func (l *compactApplicationLink) preparePublication(ctx context.Context, work []compactApplicationWork, busy map[int]bool) (*compactPublishJob, error) {
	j := &compactPublishJob{}
	var wires [][]byte
	for _, w := range work {
		if !l.io.channel.HasPending(w.seq) {
			continue
		}
		j.active = append(j.active, w)
		wires = append(wires, w.wire)
		j.recovery = j.recovery || l.io.pending[w.seq].attempts > 0
	}
	if len(j.active) == 0 {
		return nil, nil
	}
	class := 0
	if j.active[0].class != 0 {
		class = 1
	}
	body, err := v160.Pack(wires)
	if err != nil {
		return nil, err
	}
	lane, err := l.io.chooseExcept(ctx, class, j.recovery, busy)
	if err != nil {
		return nil, err
	}
	// A ready CONTROL record may carry a separate authenticated receipt
	// record in the same physical container. The session owner detaches IDs
	// only after the lane and complete packed body have been validated.
	if class == 0 && l.io.tuning.feedbackPiggyback && l.io.asyncControl != nil && len(l.io.receipts) > 0 {
		ids := make([]uint64, 0, min(256, len(l.io.receipts)))
		for seq := range l.io.receipts {
			ids = append(ids, seq)
			if len(ids) == cap(ids) {
				break
			}
		}
		wire, _, e := l.io.channel.Feedback(ids)
		if e != nil {
			return nil, e
		}
		if packed, e := v160.Pack(append(wires, wire)); e == nil {
			j.feedback = ids
			body = packed
			for _, seq := range ids {
				delete(l.io.receipts, seq)
			}
			l.io.asyncControl.feedbackDue = time.Time{}
		} // If the combined body cannot fit, leave receipts for standalone delivery.
	}
	j.lane, j.body = lane, body
	return j, nil
}

func (l *compactApplicationLink) executePublication(ctx context.Context, j *compactPublishJob) {
	path := &l.io.lanes[j.lane]
	j.started = time.Now()
	for _, w := range j.active {
		if !w.queuedAt.IsZero() {
			path.trace.queue.observe(j.started.Sub(w.queuedAt), len(w.wire), 1, false)
		}
	}
	j.res, j.err = path.writer.publish(ctx, path.out, [][]byte{j.body}, j.recovery, &j.timing)
	path.trace.publish.observe(time.Since(j.started), len(j.body), len(j.active), j.err != nil)
}

func (l *compactApplicationLink) completePublication(j *compactPublishJob) error {
	if j == nil {
		return nil
	}
	for _, w := range j.active {
		if w.probeKind != "" {
			l.io.traceProbe(j.lane, w.probeToken, w.seq, w.probeKind, "queued", w.queuedAt, 0)
			l.io.traceAppendTiming(j.lane, w.probeToken, w.seq, w.probeKind, j.started, j.timing)
		}
	}
	if j.err != nil {
		for _, seq := range j.feedback {
			l.io.receipts[seq] = struct{}{}
		}
		for _, w := range j.active {
			delete(l.io.publishing, w.seq)
		}
		if len(j.res) != 0 || !errors.Is(j.err, v160.ErrCapacity) {
			// A potentially started APPEND may not return as retryable capacity.
			// Keep the physical reservation and stop this authenticated session.
			if errors.Is(j.err, v160.ErrCapacity) {
				return l.io.fail(fmt.Errorf("compact ambiguous publication: %v: %w", j.err, v160.ErrConflict))
			}
			return l.io.fail(fmt.Errorf("compact publish account=%s direction=%s: %w", l.io.lanes[j.lane].writer.id, l.io.lanes[j.lane].out.Folder.Type, j.err))
		}
		return j.err
	}
	path := &l.io.lanes[j.lane]
	for _, w := range j.active {
		path.sent += uint64(len(w.wire))
		if !w.queuedAt.IsZero() {
			l.io.traceRecord(j.lane, w.seq, "queue", w.queuedAt, 0)
		}
		l.io.traceRecord(j.lane, w.seq, "append_start", j.started, 0)
		l.io.traceRecord(j.lane, w.seq, "append_confirmed", time.Now(), time.Since(j.started))
		active := l.io.publishing[w.seq]
		delete(l.io.publishing, w.seq)
		// A first-copy authenticated receipt can precede APPENDUID. Count it
		// after the physical confirmation, without resurrecting flight debt.
		// A repair is ambiguous and must not train either path.
		if !l.io.channel.HasPending(w.seq) {
			if !active.repair && !active.received.IsZero() {
				path.delivered += uint64(len(w.wire))
				path.observeReceipt(active.received.Sub(j.started))
				path.trace.earlyReceipts++
				l.io.traceRecord(j.lane, w.seq, "receipt_early", active.received, active.received.Sub(j.started))
				path.trace.receipt.observe(active.received.Sub(j.started), len(w.wire), 1, false)
			}
			continue
		}
		p := l.io.pending[w.seq]
		if p.attempts > 0 {
			path.trace.repairs++
			l.io.lanes[p.lane].flight -= p.bytes
		} else {
			p.bytes = len(w.wire)
		}
		p.lane, p.sent, p.attempts = j.lane, j.started, p.attempts+1
		l.io.pending[w.seq] = p
		path.flight += p.bytes
	}
	return nil
}

func (l *compactApplicationLink) publish(ctx context.Context, work []compactApplicationWork) error {
	j, err := l.preparePublication(ctx, work, nil)
	if err != nil || j == nil {
		return err
	}
	l.executePublication(ctx, j)
	return l.completePublication(j)
}

func (l *compactApplicationLink) publishRound(ctx context.Context, batches [][]compactApplicationWork) (retry [][]compactApplicationWork, progress bool, order []int, fetched []compactFetched, err error) {
	busy := map[int]bool{}
	jobs := make([]*compactPublishJob, len(batches))
	for i, batch := range batches {
		j, e := l.preparePublication(ctx, batch, busy)
		if errors.Is(e, v160.ErrCapacity) {
			retry = append(retry, batch)
			continue
		}
		if e != nil {
			return nil, false, nil, nil, e
		}
		jobs[i] = j
		if j != nil {
			busy[j.lane] = true
		} else {
			for _, w := range batch {
				l.finished(w.seq)
			}
		}
	}
	var wg sync.WaitGroup
	for _, j := range jobs {
		if j != nil {
			wg.Add(1)
			go func() { defer wg.Done(); l.executePublication(ctx, j) }()
		}
	}
	if l.io.tuning.overlapIO && !l.io.tuning.asyncRead && len(busy) > 0 {
		order, fetched = l.io.fetchRound(ctx)
	}
	wg.Wait()
	for i, j := range jobs {
		if j == nil {
			continue
		}
		e := l.completePublication(j)
		if errors.Is(e, v160.ErrCapacity) {
			retry = append(retry, batches[i])
			continue
		}
		if e != nil {
			err = errors.Join(err, e)
			continue
		}
		for _, w := range batches[i] {
			l.finished(w.seq)
		}
		progress = true
	}
	return
}

func (l *compactApplicationLink) batchLimits(class int) (int, int) {
	limit, records := l.bulkBodyLimit(), compactBulkRecords
	if l.io.tuning.bulkRecords > 0 {
		records = min(l.io.tuning.bulkRecords, v160.MaxRecords)
	}
	if class != 2 {
		if class != 0 || l.io.tuning.controlBatch <= 1 {
			return limit, 1
		}
		limit, records = 16<<10, min(l.io.tuning.controlBatch, 8)
	}
	return limit, records
}
func compactBatchSize(batch []compactApplicationWork) int {
	n := 0
	for _, w := range batch {
		n += len(w.wire) + 10
	}
	return n
}
func (l *compactApplicationLink) fillBatch(class int, batch []compactApplicationWork, lookahead **compactApplicationWork) []compactApplicationWork {
	limit, records := l.batchLimits(class)
	size := compactBatchSize(batch)
	for len(batch) < records {
		var w compactApplicationWork
		if *lookahead != nil {
			w = **lookahead
			*lookahead = nil
		} else {
			select {
			case w = <-l.work[class]:
			default:
				return batch
			}
		}
		if len(batch) > 0 && size+len(w.wire)+10 > limit {
			*lookahead = &w
			return batch
		}
		batch = append(batch, w)
		size += len(w.wire) + 10
	}
	return batch
}
func (l *compactApplicationLink) nextBatch(class int, lookahead **compactApplicationWork) []compactApplicationWork {
	return l.fillBatch(class, nil, lookahead)
}

func (l *compactApplicationLink) run(s *Session) {
	defer func() {
		l.snapshotAt, l.traceAt = time.Time{}, time.Time{}
		l.updateSnapshot()
		close(l.finishedRun)
	}()
	ctx := s.ctx
	l.updateSnapshot()
	l.io.onPathControl = func(lane int, f v160.Frame) error {
		err := l.probes.receive(l.io, lane, f)
		if err == nil {
			s.lastInbound.Store(time.Now().UnixNano())
		}
		return err
	}
	l.io.onReceipt = func(ids []uint64) error {
		s.lastInbound.Store(time.Now().UnixNano())
		return s.applyReceipts(ids)
	}
	apply := func(fs []v160.Frame) error {
		// The existing application engine commits one operation atomically.
		// Do not partially apply a multi-frame record. Physical containers may
		// still batch any number of independently authenticated records.
		if len(fs) != 1 {
			return v160.ErrProtocol
		}
		f, err := fromCompactFrame(fs[0])
		if err != nil {
			return err
		}
		err = s.apply(f)
		if errors.Is(err, ErrCapacity) {
			return v160.ErrCapacity
		}
		if err == nil {
			s.lastInbound.Store(time.Now().UnixNano())
		}
		return err
	}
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
		for class := range l.work {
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
