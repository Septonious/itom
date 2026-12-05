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
	io               *compactSessionIO
	mu               sync.Mutex
	queued           map[uint64]bool
	work             [compactClassCount]chan compactApplicationWork
	wake             chan struct{}
	closed           chan struct{}
	finishedRun      chan struct{}
	once             sync.Once
	probes           *compactProbes
	snapshot         atomic.Pointer[MailSnapshot]
	snapshotAt       time.Time
	traceRejected    [compactClassCount]atomic.Uint64
	bufferedBulk     atomic.Int64 // wire bytes waiting in the bulk channel
	lastHedge        time.Time    // owner only
	lastBulkActivity time.Time    // owner only, incoming or outgoing bulk
	hedgeInFlight    int

	capacity         directionCapacity
	directionWindows compactDirectionWindowRing
	traceAt          time.Time
	lastTrace        atomic.Pointer[CompactTraceSnapshot]
}

const (
	compactControlClass = iota
	compactSetupClass
	compactBulkClass
	compactEstablishedClass
	compactFeedbackClass
	compactClassCount
)

var errCompactWorkPending = errors.New("record already queued for publication")

type compactApplicationWork struct {
	seq          uint64
	kind         byte
	wire         []byte
	class        int
	queuedAt     time.Time
	payloadBytes int
	probeKind    string
	probeToken   uint64
}

func newCompactApplicationSession(ctx context.Context, io *compactSessionIO, dial func(context.Context, string, string) (net.Conn, error)) (*Session, *compactApplicationLink, error) {
	if io == nil || io.closed || io.candidate.phase != compactActive {
		return nil, nil, v160.ErrState
	}
	link := &compactApplicationLink{probes: newCompactProbes(), io: io, queued: make(map[uint64]bool), wake: make(chan struct{}, 1), closed: make(chan struct{}), finishedRun: make(chan struct{})}
	link.work[compactEstablishedClass] = make(chan compactApplicationWork, 32)
	link.work[compactFeedbackClass] = make(chan compactApplicationWork, 64)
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

func (l *compactApplicationLink) classFor(p *pendingPacket) int {
	if p.kind != frameData {
		if l.io.tuning.reference == nil && (p.kind == frameWindow || p.kind == frameGap) {
			return compactFeedbackClass
		}
		return compactControlClass
	}
	if !p.priority || p.payloadBytes > compactShortPayload {
		return compactBulkClass
	}
	if p.responsive && l.io.tuning.reference == nil {
		return compactEstablishedClass
	}
	return compactSetupClass
}

func (l *compactApplicationLink) sendRecord(ctx context.Context, p *pendingPacket, class int) error {
	wire := p.wire
	if len(wire) <= v160.RecordOverhead || len(wire) > v160.MaxRecord {
		return ErrProtocol
	}
	seq := binary.BigEndian.Uint64(wire[:8])
	if !l.io.channel.HasPending(seq) {
		return errCompactWorkPending // receipt or terminal transition raced the dispatcher
	}
	var probeKind string
	var payloadBytes int
	switch p.kind {
	case framePing:
		probeKind = "session_ping"
	case framePong:
		probeKind = "session_pong"
	case frameData:
		payloadBytes = p.payloadBytes
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.closed:
		return ErrClosed
	default:
	}
	// The producer mutex serializes enqueues. Readers only make more room.
	if l.queued[seq] {
		return errCompactWorkPending
	}
	if len(l.work[class]) == cap(l.work[class]) {
		l.traceRejected[class].Add(1)
		return ErrCapacity
	}
	if class == 2 {
		l.bufferedBulk.Add(int64(len(wire)))
	}
	l.queued[seq] = true
	l.work[class] <- compactApplicationWork{seq: seq, kind: p.kind, wire: wire, class: class, payloadBytes: payloadBytes, queuedAt: time.Now(), probeKind: probeKind, probeToken: p.offset}
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return nil
}

func (l *compactApplicationLink) finished(seq uint64) {
	l.mu.Lock()
	delete(l.queued, seq)
	l.mu.Unlock()
}

// Bulk batches contain only ready immutable records. No timer delays a small
// record, and a physical APPEND is never treated as peer delivery. Cap bodies
// below the physical-account byte budget of a full DATA slot.
const compactShortPayload = 4096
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
	path     *compactIOLane
	active   []compactApplicationWork
	feedback []uint64
	lane     int
	body     []byte
	recovery bool
	pipeline bool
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
	if j.active[0].class == 2 || j.active[0].class == 1 {
		class = 1
	}
	// Young, isolated small stream writes use spare ordinary CONTROL roles.
	// Never put a synchronizing literal on this fast path; leave established
	// slots reserved and fall back to DATA when ordinary CONTROL is busy.
	setupControl := false
	if l.io.fastPolicy(l.io.tuning.setupOnControl) && !l.capacity.cellular && j.active[0].class == compactSetupClass && len(l.io.lanes) >= 12 && len(wires) == 1 {
		if packed, e := v160.Pack(wires); e == nil && len(encodeMail(packed)) <= 4096 {
			class = 0
			setupControl = true
		}
	}
	// Keep established interactive requests independent of bursts of new
	// OPENs. Pinned account probes and custody traffic still own their routes.
	if class == 0 && len(l.io.lanes) >= 12 && l.io.tuning.reference == nil && busy == nil {
		busy = make(map[int]bool)
		for i := 0; i < len(l.io.lanes); i += 2 {
			if (i < l.io.responsePartition()) != (j.active[0].class == compactEstablishedClass) {
				busy[i] = true
			}
		}
	}
	// A single small established DATA record can use a spare ready DATA
	// writer directly, without redundant APPENDs. Keep CONTROL as the
	// fallback and never bypass the bulk or physical-account fences.
	if l.io.fastPolicy(l.io.tuning.quietDataPrimary) && !l.capacity.cellular && !j.recovery && j.active[0].class == compactEstablishedClass && len(wires) == 1 && len(l.io.lanes) >= 12 && l.bufferedBulk.Load() == 0 && time.Since(l.lastBulkActivity) >= time.Second {
		if packed, e := v160.Pack(wires); e == nil && len(encodeMail(packed)) <= 4096 {
			reserved := l.probes.reservedControl(l.io)
			avoid := make(map[int]bool)
			free := 0
			for i := 1; i < len(l.io.lanes); i += 2 {
				p, control := &l.io.lanes[i], i-1
				if reserved[control] || busy[i] || l.io.writerBusy[control] != compactWriterIdle || l.io.lanes[control].transition != nil || l.io.writerBusy[i] != compactWriterIdle || p.standby || p.transition != nil || p.out.Generation == 0 || p.flight != 0 {
					avoid[i] = true
				} else {
					free++
				}
			}
			if free >= 3 {
				lane, err := l.io.chooseExcept(ctx, 1, false, avoid)
				if err == nil {
					j.body, j.lane, j.path = packed, lane, &l.io.lanes[lane]
					return j, nil
				}
				if !errors.Is(err, v160.ErrCapacity) {
					return nil, err
				}
			}
		}
	}
	var lane int
	var err error
	if class == 0 && l.io.fastPolicy(l.io.tuning.responseIsolation) && l.probes != nil {
		protected := make(map[int]bool, len(busy)+len(l.probes.waiting)+len(l.probes.replies))
		for i, v := range busy {
			protected[i] = v
		}
		for _, q := range l.probes.waiting {
			protected[q.lane] = true
		}
		for _, q := range l.probes.replies {
			protected[q.lane] = true
		}
		for _, q := range l.probes.deferred {
			for i := 0; i < len(l.io.lanes); i += 2 {
				if l.io.lanes[i].writer.id == q.account {
					protected[i] = true
				}
			}
		}
		lane, err = l.io.chooseExcept(ctx, class, j.recovery, protected)
		if errors.Is(err, v160.ErrCapacity) {
			lane, err = l.io.chooseExcept(ctx, class, j.recovery, busy)
		}
	} else {
		lane, err = l.io.chooseExcept(ctx, class, j.recovery, busy)
	}
	if setupControl && errors.Is(err, v160.ErrCapacity) {
		class = 1
		lane, err = l.io.chooseExcept(ctx, class, j.recovery, nil)
	}
	if j.active[0].class == compactEstablishedClass && errors.Is(err, v160.ErrCapacity) {
		lane, err = l.io.chooseExcept(ctx, class, j.recovery, nil)
	}
	// Only when no independent idle writer can accept the record, admit a
	// second established short publication on a fenced CONTROL writer.
	// This does not consume a third tag, bulk credit or a rotation slot.
	if errors.Is(err, v160.ErrCapacity) && l.io.fastPolicy(l.io.tuning.applicationPipeline) && !l.capacity.cellular && !j.recovery && j.active[0].class == compactEstablishedClass && len(wires) == 1 && len(l.io.lanes) >= 12 {
		if packed, e := v160.Pack(wires); e == nil && len(encodeMail(packed)) <= 4096 {
			lane, err = l.chooseSharedResponse(ctx, packed)
		}
	}
	if err != nil {
		return nil, err
	}
	// A ready CONTROL record may carry a separate authenticated receipt
	// record in the same physical container. The session owner detaches IDs
	// only after the lane and complete packed body have been validated.
	if (j.active[0].class == compactControlClass || j.active[0].class == compactFeedbackClass || l.io.fastPolicy(l.io.tuning.priorityReceiptIsolation) && j.active[0].class == compactEstablishedClass && len(l.io.acks) == 0) && l.io.tuning.feedbackPiggyback && l.io.asyncControl != nil && len(l.io.receipts) > 0 {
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
		if packed, e := v160.Pack(append(wires, wire)); e == nil && (!l.io.fastPolicy(l.io.tuning.priorityReceiptIsolation) || j.active[0].class != compactEstablishedClass || len(encodeMail(packed)) <= 4096) {
			j.feedback = ids
			j.body = packed
			for _, seq := range ids {
				delete(l.io.receipts, seq)
			}
			l.io.asyncControl.feedbackDue = time.Time{}
		} // If the combined body cannot fit, leave receipts for standalone delivery.
	}
	// A busy writer returns the immutable records for retry. Materialize
	// their container only once a lane can take it. Pack checks the size
	// before allocating, including when a receipt cannot fit.
	if j.body == nil {
		j.body, err = v160.Pack(wires)
		if err != nil {
			return nil, err
		}
	}
	j.lane, j.path = lane, &l.io.lanes[lane]
	return j, nil
}

func (l *compactApplicationLink) executePublication(ctx context.Context, j *compactPublishJob) {
	path := j.path
	j.started = time.Now()
	for _, w := range j.active {
		if !w.queuedAt.IsZero() {
			path.trace.queue.observe(j.started.Sub(w.queuedAt), len(w.wire), 1, false)
		}
	}
	var cfg *MailAccount
	if roster := l.io.roster; roster != nil {
		if account, ok := roster.configs[path.writer.id]; ok {
			cfg = &account
		}
	}
	fn := path.writer.publishCarrier
	if j.pipeline {
		fn = path.writer.publishPipelinedCarrier
	}
	j.res, j.err = fn(ctx, path.out, j.body, j.recovery, cfg,
		compactPublicationClasses[j.active[0].class], j.active[0].seq, j.active[len(j.active)-1].seq, &j.timing)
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
		if active.hedged || l.io.pending[w.seq].hedged {
			path.ambiguousSent += uint64(len(w.wire))
		}
		delete(l.io.publishing, w.seq)
		// A first-copy authenticated receipt can precede APPENDUID. Count it
		// after the physical confirmation, without resurrecting flight debt.
		// A repair is ambiguous and must not train either path.
		if !l.io.channel.HasPending(w.seq) {
			if !active.repair && !active.received.IsZero() {
				if active.hedged {
					if !w.queuedAt.IsZero() {
						l.capacity.observeDelay(active.received.Sub(w.queuedAt))
					}
					l.io.traceRecord(j.lane, w.seq, "receipt_hedged_early", active.received, active.received.Sub(j.started))
					continue
				}
				path.delivered += uint64(len(w.wire))
				path.deliveredPayload += uint64(w.payloadBytes)
				path.observeReceipt(active.received.Sub(j.started))
				if w.class != 2 && !w.queuedAt.IsZero() {
					l.capacity.observeDelay(active.received.Sub(w.queuedAt))
				}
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
			p.payloadBytes = w.payloadBytes
		}
		p.hedged = p.hedged || active.hedged
		p.small = w.class != 2
		p.queuedAt = w.queuedAt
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
		if class != compactControlClass && class != compactFeedbackClass || l.io.tuning.controlBatch <= 1 {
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
				if class == 2 {
					l.bufferedBulk.Add(-int64(len(w.wire)))
				}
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
		if l.io.roster != nil && (fs[0].Kind == v160.Grant || fs[0].Kind == v160.GrantAck || fs[0].Kind == v160.GrantDemand) {
			return l.io.roster.receive(s, l.io, fs[0])
		}
		f, err := fromCompactFrame(fs[0])
		if err != nil {
			return err
		}
		if f.kind == frameData && len(f.data) > compactShortPayload {
			l.lastBulkActivity = time.Now()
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
	if l.io.tuning.reference != nil {
		l.io.tuning.reference(l, s, apply)
		return
	}
	if err := l.serveDirection(s, apply); err != nil {
		s.fail(err)
	}
}
