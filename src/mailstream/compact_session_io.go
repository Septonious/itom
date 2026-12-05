package mailstream

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"itom.local/mailstream/v160"
)

type compactWriterWork string

const (
	compactWriterIdle        compactWriterWork = ""
	compactWriterApplication compactWriterWork = "application_append"
	compactWriterFeedback    compactWriterWork = "feedback_append"
	compactWriterReceipt     compactWriterWork = "receipt_append"
	compactWriterHedge       compactWriterWork = "interactive_hedge"
	compactWriterProbe       compactWriterWork = "probe_append"
	compactWriterMaintenance compactWriterWork = "mailbox_maintenance"
)

// compactSessionIO is the session-scoped carrier owner. All methods are called
// by one receive/scheduling owner. Provider roles may be independently opened;
// no mutable cursor, record sequence, or transition belongs to a user globally.
// The application endpoint must not publish to these folders through IMAPLink.
// Production endpoints and carrier regression fixtures share this owner.
type compactSessionIO struct {
	roster             *liveRoster
	tuning             compactTuning
	traceEvents        compactTraceRing
	probeEvents        compactTraceRing
	candidate          *compactCandidate
	channel            *v160.ReliableChannel
	lanes              []compactIOLane // per account: CONTROL, DATA
	grant              map[string]bool
	pending            map[uint64]compactPublication
	nextPath           [2]int
	acks               [][]byte
	receipts           map[uint64]struct{}
	closed             bool
	writerBusy         map[int]compactWriterWork
	pipelineDepth      map[int]int
	quietFastPath      bool // scheduler owner; jobs retain their admission mode
	desktopControlPath bool // owner-only; independent of quiet speculation
	publishing         map[uint64]compactActiveAppend
	asyncControl       *compactAsyncControl
	maintenance        *compactAsyncMaintenance
	onSmallDelay       func(time.Duration)
	onReceipt          func([]uint64) error
	onPathControl      func(int, v160.Frame) error
}

// Zero values retain the original checkpoint behavior. All variants preserve
// provider hard caps and the single authenticated replay/receipt owner.
type compactTuning struct {
	desktopFlightOwnsBackoff                                                                                                     bool
	desktopStableRestore                                                                                                         bool
	desktopCorroboratedBackoff                                                                                                   bool
	loadedControlNotifications                                                                                                   bool
	smallServiceRanking                                                                                                          bool
	loadedControlPipeline                                                                                                        bool
	hedgeAccountIsolation                                                                                                        bool
	receiptPipeline                                                                                                              bool
	auditedQuietNotifications                                                                                                    bool
	interruptibleQuietNotifications                                                                                              bool
	quietOnlyCombined                                                                                                            bool
	quietControlNotifications                                                                                                    bool
	tripleDataHedge, applicationPipeline, responseIsolation, dataHedge, setupOnControl, priorityReceiptIsolation                 bool
	controlPipeline, interactiveHedge                                                                                            bool
	useCurrentRuntime                                                                                                            bool
	reference                                                                                                                    func(*compactApplicationLink, *Session, func([]v160.Frame) error)
	readPage, bulkBody, bulkPaths, controlBatch, rotateBytes, bulkRecords, initialFlight, feedbackPaths                          int
	overlapIO, asyncRead, asyncWrite, batchLedger, warmSlots, asyncControl, reserveInteractive, asyncRotation, feedbackPiggyback bool
	bulkCoalesce, pollDataBackoff, pollControlBackoff, feedbackCoalesce                                                          time.Duration
}

// This is the selected compact-carrier experiment, not an accepted field
// candidate. It does not change the absolute message, byte or replay caps.
func compactPreviousTuning() compactTuning {
	return compactTuning{readPage: 8, bulkBody: 256 << 10, bulkPaths: 6, controlBatch: 8, rotateBytes: 16 << 20, bulkRecords: 16, overlapIO: true}
}

func compactRC10Tuning() compactTuning {
	t := compactPreviousTuning()
	t.asyncRead, t.asyncWrite, t.warmSlots, t.asyncControl = true, true, false, true
	t.bulkPaths, t.bulkRecords, t.bulkCoalesce, t.reserveInteractive = 8, 128, 8*time.Millisecond, false
	t.initialFlight = 2 << 20
	t.asyncRotation = true
	return t
}

// Physical record limits remain compatible with the authenticated compact carrier.
func compactDefaultTuning() compactTuning {
	t := compactRC10Tuning()
	t.bulkBody = v160.MaxContainer
	t.feedbackPiggyback = true
	t.feedbackCoalesce, t.bulkCoalesce = time.Millisecond, 2*time.Millisecond
	t.pollControlBackoff, t.pollDataBackoff = 4*time.Millisecond, 8*time.Millisecond
	return t
}

type compactIOLane struct {
	publicationClass                        int // owned by the scheduler while an application APPEND is in flight
	standby                                 bool
	writer, reader                          *compactMailbox
	trace                                   *compactLaneTrace
	out                                     v160.FolderLease
	in                                      compactReadCursor
	transition                              *compactTransition
	sent, delivered, received               uint64
	ambiguousSent                           uint64 // physical copies without independent path evidence
	deliveredPayload                        uint64
	probeRTT                                time.Duration
	probeAt                                 time.Time
	flight                                  int
	receiptRTT                              time.Duration
	smallServiceMean, smallServiceDeviation time.Duration
	smallServiceAt                          time.Time
	smallServicePipe                        uint64
	nextSlotProbe                           time.Time
}

// A single session owns the record sequence space across all authorized paths.
// Owner-only evidence for a record whose physical APPEND is still in flight.
// A receipt for a retransmission cannot prove which copy reached the peer.
type compactActiveAppend struct {
	repair, hedged bool
	received       time.Time
}

type compactPublication struct {
	small, hedged         bool
	queuedAt              time.Time
	lane, bytes, attempts int
	payloadBytes          int
	sent                  time.Time
}

func parseCompactGrant(raw []byte) (map[string]bool, error) {
	if len(raw) == 0 || len(raw) > 4096 {
		return nil, v160.ErrProtocol
	}
	grant := make(map[string]bool)
	for _, id := range strings.Split(string(raw), ",") {
		if !validIdentity(id) || grant[id] {
			return nil, v160.ErrProtocol
		}
		grant[id] = true
	}
	return grant, nil
}

// The bootstrap owner remains the CONTROL writer. All other roles must be
// separately owned sockets for the same physical account and registry.
func newCompactSessionIO(c *compactCandidate, controlReader, dataWriter, dataReader *compactMailbox) (*compactSessionIO, error) {
	if c == nil || c.phase != compactActive || c.owner == nil || c.cipher == nil || len(c.peerUIDs) != 2 || c.peerValidity == 0 {
		return nil, v160.ErrState
	}
	if c.ioBound {
		return nil, v160.ErrConflict
	}
	grant, err := parseCompactGrant(c.grant)
	if err != nil {
		return nil, err
	}
	s := &compactSessionIO{tuning: compactDefaultTuning(), candidate: c, channel: v160.NewReliableChannel(c.cipher), receipts: make(map[uint64]struct{}), pending: make(map[uint64]compactPublication), grant: grant}
	if err := s.addAccount(c.owner, controlReader, dataWriter, dataReader, true); err != nil {
		return nil, err
	}
	c.ioBound = true
	return s, nil
}

// Additional paths share the authenticated session lease, cipher, replay
// window and receipt owner, but never share a provider connection. Logical
// IDs are authorized by the authenticated grant; physical aliases cannot
// create a second independent storage budget or writer for the same account.
func (s *compactSessionIO) addAccount(controlWriter, controlReader, dataWriter, dataReader *compactMailbox, bootstrap bool) error {
	c := s.candidate
	if s.closed || controlWriter == nil || !validIdentity(controlWriter.id) || !s.grant[controlWriter.id] || (bootstrap && (len(s.lanes) != 0 || controlWriter != c.owner)) || (!bootstrap && len(s.lanes) == 0) {
		return v160.ErrConflict
	}
	for _, l := range s.lanes {
		if l.writer.account == controlWriter.account || l.writer.id == controlWriter.id {
			return v160.ErrConflict
		}
	}
	roles := []*compactMailbox{controlWriter, controlReader, dataWriter, dataReader}
	for i, role := range roles {
		if role == nil || role.registry != c.owner.registry || role.account != controlWriter.account || role.id != controlWriter.id || role.client != c.owner.client {
			return v160.ErrConflict
		}
		for _, prev := range roles[:i] {
			if role.currentPipe() == prev.currentPipe() {
				return v160.ErrConflict
			}
		}
		for _, l := range s.lanes {
			if role.currentPipe() == l.writer.currentPipe() || role.currentPipe() == l.reader.currentPipe() {
				return v160.ErrConflict
			}
		}
	}
	out, in, cout, cin := v160.DataUp, v160.DataDown, v160.ControlUp, v160.ControlDown
	if !c.owner.client {
		out, in, cout, cin = in, out, cin, cout
	}
	lane := func(w, r *compactMailbox, out, in v160.Traffic) compactIOLane {
		return compactIOLane{trace: &compactLaneTrace{}, writer: w, reader: r, out: v160.FolderLease{Folder: v160.Folder{Key: c.lease.Key, Type: out}}, in: compactReadCursor{folder: v160.Folder{Key: c.lease.Key, Type: in}}}
	}
	control := lane(controlWriter, controlReader, cout, cin)
	if bootstrap {
		control.out = c.out
		control.in = compactReadCursor{folder: c.peer, validity: c.peerValidity, uids: slices.Clone(c.peerUIDs)}
	}
	s.lanes = append(s.lanes, control, lane(dataWriter, dataReader, out, in))
	return nil
}

// Directional cost uses only receipts for records actually published on this
// path, not APPEND completion or traffic from the opposite direction. A
// rotating tie break explores unsampled paths; in-flight bytes avoid piling
// the whole burst onto the currently fastest path.
// Reserve three response writers only with a sufficiently wide grant.
// A smaller grant retains its existing scheduling and resource limits.
func (s *compactSessionIO) responsePartition() int {
	if s.fastPolicy(s.tuning.responseIsolation) && len(s.lanes) >= 16 {
		return 6
	}
	return 4
}

func (s *compactSessionIO) choose(ctx context.Context, class int, recovery bool) (int, error) {
	return s.chooseExcept(ctx, class, recovery, nil)
}

func (s *compactSessionIO) chooseExcept(ctx context.Context, class int, recovery bool, busy map[int]bool, small ...bool) (int, error) {
	if s.closed || class < 0 || class > 1 || len(s.lanes) == 0 {
		return 0, v160.ErrState
	}
	n := len(s.lanes) / 2
	order := make([]int, n)
	for i := range order {
		order[i] = 2*((s.nextPath[class]+i)%n) + class
	}
	rankSmall := !recovery && len(small) == 1 && small[0] && s.fastPolicy(s.tuning.smallServiceRanking)
	now := time.Now()
	cost := func(i int) time.Duration {
		l := &s.lanes[i]
		rtt := l.receiptRTT
		if rankSmall {
			if estimate, ok := l.smallServiceCost(now); ok {
				rtt = estimate
			}
		}
		if rtt == 0 {
			rtt = 100 * time.Millisecond
		}
		// Initial 4 MiB/s service proxy; bounded and deliberately not a claimed
		// bandwidth estimator. It prevents a long in-flight queue winning on RTT.
		return rtt + time.Duration(l.flight)*time.Second/(4<<20)
	}
	slices.SortStableFunc(order, func(a, b int) int {
		// Give each newly granted path one useful sample before locking in
		// a preference; outstanding probes do not receive unlimited priority.
		x, y := &s.lanes[a], &s.lanes[b]
		if rankSmall {
			_, xFresh := x.smallServiceCost(now)
			_, yFresh := y.smallServiceCost(now)
			if xFresh != yFresh {
				if !xFresh {
					return -1
				}
				return 1
			}
		} else if !recovery && x.independentPublication() != y.independentPublication() {
			if !x.independentPublication() {
				return -1
			}
			return 1
		}
		return cmp.Compare(cost(a), cost(b))
	})
	for _, i := range order {
		if s.lanes[i].standby || busy[i] || s.writerBusy[i] != compactWriterIdle {
			continue
		}
		if err := s.writable(ctx, i, recovery); err != nil {
			if errors.Is(err, v160.ErrCapacity) {
				continue
			}
			return 0, err
		}
		s.nextPath[class] = (i/2 + 1) % n
		return i, nil
	}
	return 0, v160.ErrCapacity
}

// Ensure a writable slot before allocating a record sequence. Only one
// predecessor per lane can await acknowledgement, so a slow peer cannot
// consume all 64 slots. A failed transition remains fenced/owned for cleanup.
func (s *compactSessionIO) writable(ctx context.Context, lane int, recovery bool, share ...bool) error {
	if s.closed || lane < 0 || lane >= len(s.lanes) {
		return v160.ErrState
	}
	if s.writerBusy[lane] != compactWriterIdle {
		if len(share) == 1 && share[0] && s.canShareControl(lane) {
			return nil
		}
		return v160.ErrCapacity
	}
	l := &s.lanes[lane]
	if lane%2 == 1 && s.maintenance != nil && s.roster != nil && compactDataWriterDisconnected(l.writer.currentPipe()) {
		return v160.ErrCapacity
	}
	if l.out.Generation == 0 {
		if s.maintenance != nil && s.tuning.reference == nil {
			s.maintenance.openInitial(lane)
			return v160.ErrCapacity
		}
		fl, err := l.writer.create(ctx, s.candidate.lease, l.out.Folder.Type, 0)
		if err != nil {
			return s.fail(fmt.Errorf("compact initial slot account=%s direction=%s: %w", l.writer.id, l.out.Folder.Type, err))
		}
		l.out = fl
	}
	// A prepared successor may be waiting for reliable control credit.
	// The predecessor is already stopped, so never write to it again.
	if l.transition != nil && !l.transition.announced {
		if s.maintenance != nil {
			if err := s.maintenance.announce(lane); err != nil {
				return err
			}
			return v160.ErrCapacity
		}
		if err := l.transition.announce(ctx, s.channel); err != nil {
			if errors.Is(err, v160.ErrCapacity) && l.transition.wire == nil {
				return err
			}
			return s.fail(err)
		}
		l.out = l.transition.next
	}
	p, err := l.writer.registry.Proof(l.out)
	if err != nil {
		return s.fail(err)
	}
	limit := l.out.Folder.Type.OrdinaryLimit()
	if recovery {
		limit = l.out.Folder.Type.Capacity()
	}
	early := lane%2 == 1 && s.tuning.rotateBytes > 0 && p.Bytes >= s.tuning.rotateBytes
	if p.Messages < limit && !early {
		return nil
	}
	if l.transition != nil {
		return v160.ErrCapacity
	}
	if s.maintenance != nil {
		s.maintenance.prepare(lane)
		return v160.ErrCapacity
	}
	t, err := prepareCompactTransition(ctx, l.writer, l.out)
	if err != nil {
		return s.fail(err)
	}
	l.transition = t
	if err = t.announce(ctx, s.channel); err != nil {
		if errors.Is(err, v160.ErrCapacity) && t.wire == nil {
			return err
		}
		return s.fail(err)
	}
	l.out = t.next
	return nil
}

func (s *compactSessionIO) publish(ctx context.Context, lane int, wire []byte, recovery bool) error {
	if err := s.writable(ctx, lane, recovery); err != nil {
		return err
	}
	body, err := v160.Pack([][]byte{wire})
	if err != nil {
		return err
	}
	l := &s.lanes[lane]
	res, err := l.writer.publish(ctx, l.out, [][]byte{body}, recovery)
	if err != nil && (len(res) != 0 || !errors.Is(err, v160.ErrCapacity)) {
		// Ambiguous provider mutation: stop the whole session rather than
		// retry a potentially committed operation under a new record sequence.
		return s.fail(err)
	}
	return err
}

func compactApplicationLane(frames []v160.Frame) (int, error) {
	if len(frames) == 0 {
		return 0, v160.ErrProtocol
	}
	lane := 0
	if frames[0].Kind == v160.Data || frames[0].Kind == v160.Datagram {
		lane = 1
	}
	for _, f := range frames {
		switch f.Kind {
		case v160.Ready, v160.ReadyLimit, v160.ReadyAck, v160.Receipt, v160.SequenceFloor, v160.SlotChange, v160.SlotAck:
			return 0, v160.ErrProtocol
		case v160.Data, v160.Datagram:
			if lane != 1 {
				return 0, v160.ErrProtocol
			}
		default:
			if lane != 0 {
				return 0, v160.ErrProtocol
			}
		}
	}
	return lane, nil
}

// A nonzero sequence with ErrCapacity means encryption succeeded but storage
// did not admit publication; retry the immutable record via repair, never
// construct another ciphertext. Sequence zero is reserved for bootstrap.
func (s *compactSessionIO) send(ctx context.Context, frames []v160.Frame) (uint64, error) {
	class, err := compactApplicationLane(frames)
	if err != nil {
		return 0, err
	}
	lane, err := s.choose(ctx, class, false)
	if err != nil {
		return 0, err
	}
	wire, seq, err := s.channel.Send(frames)
	if err != nil {
		return 0, err
	}
	s.pending[seq] = compactPublication{lane: lane, bytes: len(wire)}
	return seq, s.publishApplication(ctx, lane, seq, wire, false)
}

func (s *compactSessionIO) publishApplication(ctx context.Context, lane int, seq uint64, wire []byte, recovery bool) error {
	started := time.Now()
	if err := s.publish(ctx, lane, wire, recovery); err != nil {
		return err
	}
	p := s.pending[seq]
	if p.attempts > 0 {
		s.lanes[p.lane].flight -= p.bytes
	}
	p.lane, p.sent, p.attempts = lane, started, p.attempts+1
	s.pending[seq] = p
	s.lanes[lane].flight += p.bytes
	s.lanes[lane].sent += uint64(p.bytes)
	if p.hedged {
		s.lanes[lane].ambiguousSent += uint64(p.bytes)
	}
	return nil
}

// Repair only application records, with the original ciphertext and class.
// A repair may use another authorized account; never train RTT from retries.
func (s *compactSessionIO) repair(ctx context.Context, seq uint64) error {
	p, ok := s.pending[seq]
	if !ok {
		return v160.ErrState
	}
	wire, ok := s.channel.Repair(seq)
	if !ok {
		return v160.ErrState
	}
	lane, err := s.choose(ctx, p.lane%2, true)
	if err != nil {
		return err
	}
	return s.publishApplication(ctx, lane, seq, wire, true)
}

func (s *compactSessionIO) acknowledge(ids []uint64) error {
	now := time.Now()
	for _, seq := range ids {
		active, inAppend := s.publishing[seq]
		if inAppend {
			active.received = now
			s.publishing[seq] = active
		}
		p, ok := s.pending[seq]
		if !ok {
			continue
		} // rotation markers and reliable SlotAck are internal
		delete(s.pending, seq)
		if p.attempts == 0 {
			continue
		}
		l := &s.lanes[p.lane]
		l.flight -= p.bytes
		if !inAppend {
			if p.hedged {
				if p.attempts == 1 && p.small && !p.queuedAt.IsZero() && s.onSmallDelay != nil {
					s.onSmallDelay(now.Sub(p.queuedAt))
				}
				s.traceRecord(p.lane, seq, "receipt_hedged", now, now.Sub(p.sent))
				continue
			}
			l.delivered += uint64(p.bytes)
			l.deliveredPayload += uint64(p.payloadBytes)
			if p.attempts == 1 {
				l.observeReceipt(now.Sub(p.sent))
				if p.small && !p.queuedAt.IsZero() && s.onSmallDelay != nil {
					s.onSmallDelay(now.Sub(p.queuedAt))
				}
				l.trace.receipt.observe(now.Sub(p.sent), p.bytes, 1, false)
				s.traceRecord(p.lane, seq, "receipt", now, now.Sub(p.sent))
			}
		}
	}
	if s.onReceipt != nil && len(ids) > 0 {
		return s.onReceipt(ids)
	}
	return nil
}

func (l *compactIOLane) observeReceipt(sample time.Duration) {
	if sample <= 0 {
		return
	}
	if l.receiptRTT == 0 {
		l.receiptRTT = sample
	} else {
		l.receiptRTT = (7*l.receiptRTT + sample) / 8
	}
}

func (s *compactSessionIO) apply(lane int, frames []v160.Frame, apply func([]v160.Frame) error) error {
	if len(frames) == 1 && (frames[0].Kind == v160.AccountPing || frames[0].Kind == v160.AccountPong) {
		if lane%2 != 0 || s.onPathControl == nil || frames[0].Offset == 0 {
			return v160.ErrProtocol
		}
		return s.onPathControl(lane, frames[0])
	}
	if len(frames) == 1 && frames[0].Kind == v160.SlotAck {
		if lane%2 != 0 {
			return v160.ErrProtocol
		}
		for i := range s.lanes {
			t := s.lanes[i].transition
			if t != nil && t.next.Generation == frames[0].Offset {
				if err := t.validateAck(frames); err != nil {
					return err
				}
				if !t.acknowledged {
					t.acknowledged = true
				}
				return nil
			}
		}
		return v160.ErrProtocol
	}
	want, err := compactApplicationLane(frames)
	// An isolated interactive DATA record may use a CONTROL mailbox. The
	// physical size check is independent of the sender's priority hint.
	short := lane%2 == 0 && len(frames) == 1 && frames[0].Kind == v160.Data && len(frames[0].Payload) <= compactShortPayload
	if err != nil || (want != lane%2 && !short) || apply == nil {
		return v160.ErrProtocol
	}
	for _, f := range frames {
		if f.Kind == v160.Ping || f.Kind == v160.Pong {
			s.traceProbe(lane, f.Offset, 0, compactProbeKind(f.Kind), "authenticated_receive", time.Now(), 0)
		}
	}
	return apply(frames)
}

func (s *compactSessionIO) flush(ctx context.Context) error {
	if s.asyncControl != nil {
		return s.flushAsync(ctx)
	}
	for len(s.acks) != 0 {
		lane, err := s.choose(ctx, 0, true)
		if err != nil {
			return err
		}
		if err := s.publish(ctx, lane, s.acks[0], true); err != nil {
			return err
		}
		s.acks[0] = nil
		s.acks = s.acks[1:]
	}
	if len(s.receipts) == 0 {
		return nil
	}
	ids := make([]uint64, 0, min(len(s.receipts), 256))
	for seq := range s.receipts {
		ids = append(ids, seq)
		if len(ids) == cap(ids) {
			break
		}
	}
	wire, _, err := s.channel.Feedback(ids)
	if err != nil {
		return err
	}
	lane, err := s.choose(ctx, 0, true)
	if err != nil {
		return err
	}
	if err = s.publish(ctx, lane, wire, true); err != nil {
		return err
	}
	for _, seq := range ids {
		delete(s.receipts, seq)
	}
	return nil
}

// Poll one publication from each lane, CONTROL first. A missing/empty current
// folder is not a transport failure. A successor is accepted only when the
// previous inventory has been completely authenticated. Feedback and cleanup
// do not recursively enter the receive owner.
type compactFetched struct {
	asyncReader      bool
	messages         []compactMessage
	err              error
	successorChecked bool
	successorExists  bool
	successor        *compactMessage
}

// The reader phase has no authenticated cursor, replay or delivery side effects.
// It can overlap distinct APPEND owners, but all results are consumed only after
// the owner has committed publication outcomes (a receipt may arrive quickly).
func (s *compactSessionIO) fetchRound(ctx context.Context) ([]int, []compactFetched) {
	order := s.pollOrder()
	// Fetch physical publications on independent selected reader sockets.
	// Replay/cursor commits and feedback remain exclusively with this owner.
	// Bound one outstanding fetch per lane; provider stalls cannot accumulate
	// goroutines or extra logins across polling rounds.
	results := make([]compactFetched, len(s.lanes))
	if len(s.receipts) <= v160.ReplaySpan-v160.MaxRecords {
		var wg sync.WaitGroup
		for _, i := range order {
			l := &s.lanes[i]
			wg.Add(1)
			go func() {
				defer wg.Done()
				// For large grants cap the decoded payload retained by one fetch
				// round. Six-account runs retain their measured eight-page setting.
				page := min(max(1, s.tuning.readPage), max(1, (32<<20)/(len(s.lanes)*v160.MaxContainer)))
				if len(l.in.uids) >= l.in.folder.Type.Capacity() {
					results[i].err = errCompactNotYetPublished
					return
				}
				results[i].messages, results[i].err = l.reader.readCompactRange(ctx, l.in.folder, uint32(len(l.in.uids)+1), l.in.validity, v160.MaxContainer, true, page)
			}()
		}
		wg.Wait()
	} else {
		order = nil
	}
	return order, results
}

func (s *compactSessionIO) poll(ctx context.Context, apply func([]v160.Frame) error) (bool, error) {
	if s.closed {
		return false, v160.ErrState
	}
	order, results := s.fetchRound(ctx)
	return s.consumeRound(ctx, apply, order, results)
}

func (s *compactSessionIO) consumeRound(ctx context.Context, apply func([]v160.Frame) error, order []int, results []compactFetched) (bool, error) {
	if s.closed {
		return false, v160.ErrState
	}
	progress := false
	for _, i := range order {
		l := &s.lanes[i]
		if len(s.receipts) > v160.ReplaySpan-v160.MaxRecords {
			break
		}
		err := results[i].err
		if err == nil {
			for _, msg := range results[i].messages {
				if len(s.receipts) > v160.ReplaySpan-v160.MaxRecords {
					break
				}
				var result compactReadResult
				applyStart := time.Now()
				result, err = l.in.consume(msg, s.channel, func(fs []v160.Frame) error {
					for _, f := range fs {
						switch f.Kind {
						case v160.Ping, v160.Pong, v160.AccountPing, v160.AccountPong:
							kind := compactProbeKind(f.Kind)
							if !msg.inventoryVisible.IsZero() {
								s.traceProbe(i, f.Offset, 0, kind, "reader_inventory_visible", msg.inventoryVisible, 0)
							}
							if !msg.uidObserved.IsZero() {
								s.traceProbe(i, f.Offset, 0, kind, "reader_uid_observed", msg.uidObserved, 0)
							}
							if !msg.decoded.IsZero() {
								s.traceProbe(i, f.Offset, 0, kind, "reader_mime_decoded", msg.decoded, 0)
							}
							s.traceProbe(i, f.Offset, 0, kind, "reader_fetch_start", msg.fetchStarted, 0)
							s.traceProbe(i, f.Offset, 0, kind, "reader_fetch_done", msg.fetchFinished, msg.fetchFinished.Sub(msg.fetchStarted))
						}
					}
					err := s.apply(i, fs, apply)
					if err == nil {
						for _, f := range fs {
							if f.Kind == v160.Data {
								l.received += uint64(len(f.Payload))
							}
						}
					}
					return err
				})
				l.trace.apply.observe(time.Since(applyStart), len(msg.body), len(result.receipts), err != nil)
				if e := s.acknowledge(result.acknowledged); e != nil {
					return progress, s.fail(e)
				}
				for _, seq := range result.receipts {
					s.receipts[seq] = struct{}{}
					s.traceRecord(i, seq, "authenticated_receive", time.Now(), 0)
				}
				if err != nil {
					break
				}
				progress = true
			}
			if err == nil {
				continue
			}
		}
		if !errors.Is(err, errCompactNotYetPublished) && !definitelyAbsent(err) {
			if errors.Is(err, v160.ErrCapacity) {
				continue
			}
			return progress, s.fail(fmt.Errorf("compact read account=%s direction=%s slot=%d cursor=%d: %w", l.reader.id, l.in.folder.Type, l.in.folder.Slot, len(l.in.uids), err))
		}
		if l.in.validity == 0 || len(s.acks) >= len(s.lanes) {
			continue
		}
		if len(l.in.uids) < l.in.folder.Type.OrdinaryLimit() {
			if i%2 != 1 || s.tuning.rotateBytes <= 0 || len(l.in.uids) == 0 || (!results[i].asyncReader && time.Now().Before(l.nextSlotProbe)) {
				continue
			}
			// A provider can rewrite MIME bytes, so a byte threshold alone
			// cannot be the receive-side trigger. Probe successor metadata
			// at a bounded rate while at the tail, without deselecting it.
			if results[i].asyncReader {
				if !results[i].successorChecked || !results[i].successorExists {
					continue
				}
			} else {
				l.nextSlotProbe = time.Now().Add(100 * time.Millisecond)
				next := l.in.folder
				next.Slot = (next.Slot + 1) % 64
				exists, e := l.reader.compactSlotExists(ctx, next)
				if e != nil {
					return progress, s.fail(e)
				}
				if !exists {
					continue
				}
			}
		}
		var ack []byte
		var seq uint64
		if s.tuning.asyncRotation && results[i].asyncReader {
			if results[i].successor == nil {
				continue
			}
			ack, seq, err = l.in.acceptSuccessorMessage(l.reader, s.channel, *results[i].successor)
		} else {
			ack, seq, err = l.in.acceptSuccessorReceipt(ctx, l.reader, s.channel)
		}
		if errors.Is(err, errCompactNotYetPublished) || definitelyAbsent(err) || errors.Is(err, v160.ErrCapacity) {
			continue
		}
		if err != nil {
			return progress, s.fail(err)
		}
		s.acks = append(s.acks, ack)
		s.receipts[seq] = struct{}{}
		progress = true
	}
	if s.asyncControl == nil || s.tuning.reference != nil {
		if err := s.flush(ctx); err != nil && !errors.Is(err, v160.ErrCapacity) {
			return progress, err
		}
	}
	for i := range s.lanes {
		l := &s.lanes[i]
		if l.transition != nil && l.transition.acknowledged {
			if s.maintenance != nil {
				s.maintenance.cleanup(i)
				continue
			}
			if s.writerBusy[i] != compactWriterIdle {
				continue
			}
			if err := l.transition.finish(ctx); err != nil {
				return progress, err // verified cleanup can be retried
			}
			l.transition = nil
			progress = true
		}
	}
	return progress, nil
}

func (s *compactSessionIO) pollOrder() []int {
	order := make([]int, 0, len(s.lanes))
	for class := 0; class < 2; class++ {
		for i := class; i < len(s.lanes); i += 2 {
			order = append(order, i)
		}
	}
	return order
}

func (s *compactSessionIO) fail(err error) error {
	s.closed = true
	return s.candidate.fail(err)
}

// Stop the local producer before verified retirement. Role connection ownership
// is external (the server may share account sockets with other sessions).
func (s *compactSessionIO) retire(ctx context.Context) error {
	s.closed = true
	c := s.candidate
	if err := c.owner.registry.Fence(c.lease); err != nil {
		return err
	}
	if c.release != nil {
		c.release()
		c.release = nil
	}
	owners := make(map[string]*compactMailbox)
	for _, l := range s.lanes {
		owners[l.writer.account] = l.writer
	}
	return retireCompactSession(ctx, c.owner.registry, c.lease, owners)
}

// Warm a bounded set of initial physical slots on independent role sockets.
// This avoids serial CREATE/STATUS latency on the first application burst.
// Registry reservations and ownership proofs are unchanged; failed sessions
// retain every successfully created folder for audited retirement.
func (s *compactSessionIO) prepareInitialSlots(ctx context.Context) error {
	n := min(len(s.lanes), 2*max(1, s.tuning.bulkPaths))
	type initialResult struct {
		fl  v160.FolderLease
		err error
	}
	results := make([]initialResult, n)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range n {
		l := &s.lanes[i]
		if l.out.Generation != 0 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[i].err = ctx.Err()
				return
			}
			defer func() { <-sem }()
			results[i].fl, results[i].err = l.writer.create(ctx, s.candidate.lease, l.out.Folder.Type, 0)
		}()
	}
	wg.Wait()
	var err error
	for i, r := range results {
		if r.fl.Generation != 0 {
			s.lanes[i].out = r.fl
		}
		if r.err != nil {
			err = errors.Join(err, fmt.Errorf("compact eager slot account=%s direction=%s: %w", s.lanes[i].writer.id, s.lanes[i].out.Folder.Type, r.err))
		}
	}
	if err != nil {
		return s.fail(err)
	}
	return nil
}

// New fast-path admissions revert to the checkpoint policy under sustained
// or newly queued bulk. Completion uses each job's original pipeline bit.
func (s *compactSessionIO) fastPolicy(enabled bool) bool {
	return enabled && (!s.tuning.quietOnlyCombined || s.quietFastPath)
}

// A redundant physical copy may consume storage, but cannot satisfy the
// independent path exploration rule. This applies to the primary as well.
func (l *compactIOLane) independentPublication() bool { return l.sent > l.ambiguousSent }
