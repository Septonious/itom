package mailstream

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"itom.local/mailstream/v160"
)

// Link is a bounded mailbox message service, not an authenticated connection.
// Send must return ErrCapacity instead of blocking behind a full DATA writer.
// priority selects the independent control queue. Attach prepares the new
// session's inbound DATA log without scanning any previous session's DATA.
type Link interface {
	Send(context.Context, []byte, bool) error
	Receive() <-chan []byte
	Attach(context.Context, SessionID) error
	Close() error
}

const (
	maxStreams          = 64
	streamWindow        = 32 << 20
	initialStreamWindow = 256 << 10
	maxPendingBytes     = 32 << 20
	// Bound bytes independently of packet count: TLS/HTTP framing can
	// otherwise exhaust 512 slots with only a few MiB actually in flight.
	maxPendingPackets       = 2048
	controlReserve          = 64
	interactiveReserveBytes = controlReserve * (4096 + maxFrameOverhead + headerSize + 16)
	replaySlots             = 4096
)

type pendingPacket struct {
	deliveryMark                   deliveryMark
	wire                           []byte
	priority                       bool
	sent                           time.Time
	attempts                       int
	kind                           byte
	stream                         uint32
	offset                         uint64
	payloadBytes                   int
	repairRequested, earlyRepaired bool
	responsive, setup              bool
}

type Session struct {
	peerConsumedBytes                                                                atomic.Uint64
	grantUpdateMu                                                                    sync.Mutex
	grantVersion                                                                     uint64
	grantAck                                                                         atomic.Uint64
	grantRequests                                                                    chan grantRequest
	grantRequestVersion                                                              uint64 // receive owner only
	activeLimit                                                                      atomic.Int32
	accountSetMu                                                                     sync.Mutex
	accountSetVersion                                                                uint64
	accountSetAck                                                                    atomic.Uint64
	ctx                                                                              context.Context
	cancel                                                                           context.CancelFunc
	link                                                                             Link
	cipher                                                                           *cipherPair
	server                                                                           bool
	dial                                                                             func(context.Context, string, string) (net.Conn, error)
	mu                                                                               sync.Mutex
	streams                                                                          map[uint32]*Stream
	closedStreams                                                                    map[uint32]*terminalStream
	bulkOutstanding                                                                  uint64
	receiveBuffered                                                                  atomic.Int64
	readyBuffered, gapBuffered                                                       atomic.Int64
	consumedPayload, duplicatePayload, gapOpened, gapResolved, gapAborted, gapWaitNS atomic.Uint64
	receivedPayload                                                                  atomic.Uint64 // unique DATA bytes accepted, not control or retransmissions
	lastInbound                                                                      atomic.Int64
	nextStream                                                                       uint32
	pending                                                                          map[uint64]*pendingPacket
	pendingBytes                                                                     int
	delivery                                                                         deliveryWindow
	changed                                                                          chan struct{}
	wake                                                                             chan struct{}
	input                                                                            chan []byte
	receipts                                                                         *receiptQueue
	windows                                                                          *windowQueue
	receiptRetries                                                                   atomic.Uint64
	receiptRefusals                                                                  atomic.Uint64
	openRefusals                                                                     atomic.Uint64
	openWaits                                                                        atomic.Uint64
	exitOpens                                                                        exitOpenCounters
	retransmissions                                                                  uint64
	retransmittedBulkBytes                                                           uint64
	repairCredit                                                                     int
	repairRequests, repairAdmitted, repairBytes, repairCancelled, repairAckAfter     uint64
	gapReportsSent                                                                   atomic.Uint64
	seen                                                                             [replaySlots]uint64
	seenValid                                                                        [replaySlots]bool
	highest                                                                          uint64
	rtt, variation                                                                   time.Duration
	pings                                                                            map[uint64]chan struct{}
	nextPing                                                                         uint64
	peerBearerSequence                                                               uint64
	physicalCellular                                                                 bool
	bearerDelay                                                                      bearerDelayGuard
	bearerAdvertised                                                                 bool
	bearerEpoch, bearerAckEpoch                                                      uint64        // guarded by mu
	bearerConfirm                                                                    chan struct{} // one in-flight confirmation
	mobileBearer                                                                     atomic.Bool   // published by setCellularLocked; read-only fast-path snapshot
	peerDemandSequence                                                               uint64
	peerBulkPending, peerBulkDelivered                                               uint64
	peerDemandAt                                                                     time.Time
	peerDraining                                                                     bool
	peerUpload                                                                       SenderDemand
	peerUploadAt                                                                     time.Time
	accountPings                                                                     map[uint64]accountProbe
	err                                                                              error
	wg                                                                               sync.WaitGroup
}

func newSession(parent context.Context, link Link, cipher *cipherPair, server bool, dial func(context.Context, string, string) (net.Conn, error)) *Session {
	ctx, cancel := context.WithCancel(parent)
	if dial == nil {
		dial = publicDial
	}
	inputCapacity := 512
	if _, ok := link.(*IMAPLink); ok {
		// Keep the final handoff shallow so a bulk backlog cannot undo the
		// carrier receive scheduler's control priority.
		inputCapacity = 2
	}
	s := &Session{ctx: ctx, cancel: cancel, link: link, cipher: cipher, server: server, dial: dial, streams: map[uint32]*Stream{}, nextStream: 1, pending: map[uint64]*pendingPacket{}, changed: make(chan struct{}), wake: make(chan struct{}, 1), input: make(chan []byte, inputCapacity), receipts: newReceiptQueue(4096, 256), windows: newWindowQueue(), pings: map[uint64]chan struct{}{}}
	s.repairCredit = maxWire
	s.delivery.adaptive = true // Both directions use compression-safe bulk feedback.
	s.delivery.latencyFirst = true
	if compact, ok := link.(*compactApplicationLink); ok {
		s.delivery.startupFlight = compact.io.tuning.initialFlight
		s.delivery.boundedHomePacing = compact.io.tuning.reference == nil
		if s.delivery.boundedHomePacing {
			s.windows.inFlight = make(map[uint32]bool)
		}
	}
	s.closedStreams = map[uint32]*terminalStream{}
	s.lastInbound.Store(time.Now().UnixNano())
	// Sequence zero was the authenticated READY/READY_ACK. It must never
	// enter the application engine as a replayed session transition.
	s.seen[0], s.seenValid[0] = 0, true
	if !server && cipher.compact == nil {
		s.grantRequests = make(chan grantRequest, 1)
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.grantWorker() }()
		if carrier, ok := link.(*IMAPLink); ok {
			s.wg.Add(1)
			go func() { defer s.wg.Done(); s.reportAccountHealth(carrier) }()
		}
	}
	s.wg.Add(4)
	go func() { defer s.wg.Done(); <-ctx.Done(); s.fail(ErrClosed) }()
	go func() { defer s.wg.Done(); s.dispatchLoop() }()
	go func() { defer s.wg.Done(); s.windowLoop() }()
	go func() { defer s.wg.Done(); s.gapLoop() }()
	if compact, ok := link.(*compactApplicationLink); ok {
		s.wg.Add(1)
		go func() { defer s.wg.Done(); compact.run(s) }()
	} else {
		s.wg.Add(2)
		go func() { defer s.wg.Done(); s.receiveLoop() }()
		go func() { defer s.wg.Done(); s.receiptLoop() }()
	}
	if routes, ok := link.(accountAnnouncer); ok {
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.announceRoutes(routes) }()
	}
	if storage, ok := link.(StorageLink); ok {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			tick := time.NewTicker(250 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-tick.C:
					if maintenance, ok := link.(maintenanceLink); ok {
						for _, f := range maintenance.maintenanceFrames(s.cipher.id) {
							if err := s.send(s.ctx, f, true); err != nil {
								return
							}
						}
					}
				case <-s.ctx.Done():
					return
				case retired := <-storage.Retirements():
					if retired.Session != s.cipher.id {
						continue
					}
					kind := retired.Kind
					if kind == 0 {
						kind = frameRetired
					}
					data := []byte(retired.Account)
					if kind == frameSegment {
						data = binary.BigEndian.AppendUint32(data, retired.Slot)
					}
					if err := s.send(s.ctx, frame{kind: kind, offset: uint64(retired.Generation), data: data}, true); err != nil {
						return
					}
				}
			}
		}()
	}
	return s
}

func (s *Session) Done() <-chan struct{} { return s.ctx.Done() }
func (s *Session) Err() error            { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
func (s *Session) Close() error          { s.fail(ErrClosed); s.wg.Wait(); return nil }
func (s *Session) fail(err error) {
	s.mu.Lock()
	if s.err != nil {
		s.mu.Unlock()
		return
	}
	s.err = err
	s.cancel()
	close(s.changed)
	s.changed = make(chan struct{})
	streams := make([]*Stream, 0, len(s.streams))
	for _, stream := range s.streams {
		streams = append(streams, stream)
	}
	s.mu.Unlock()
	for _, stream := range streams {
		stream.abort(err)
	}
}
func (s *Session) notifyLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Session) send(ctx context.Context, f frame, priority bool) error {
	return s.enqueue(ctx, f, priority, true)
}
func (s *Session) trySend(f frame, priority bool) error { return s.enqueue(s.ctx, f, priority, false) }

// Keep the client cellular queue close to its measured publication window.
// A single maximum wire frame of lookahead allows the pacer to stay busy
// without buffering an additional full flight above a changing window.
func pendingByteLimit(allowance int, mobileUpload bool) int {
	if mobileUpload {
		return min(maxPendingBytes, allowance+maxWire)
	}
	return min(maxPendingBytes, 2*allowance)
}

func (s *Session) enqueue(ctx context.Context, f frame, priority, wait bool) error {
	plain, err := f.encode()
	if err != nil {
		return err
	}
	// Only isolated small DATA may use the finite interactive reserve.
	// Large frames always retain the bulk admission and flight limits.
	if f.kind == frameData && len(f.data) > 4096 {
		priority = false
	}
	for {
		s.mu.Lock()
		if s.err != nil {
			err = s.err
			s.mu.Unlock()
			return err
		}
		if terminal := s.closedStreams[f.stream]; terminal != nil && terminal.state == closedAbort &&
			(f.kind == frameData || f.kind == frameFIN || f.kind == frameOpen || f.kind == frameOpenOK) {
			s.mu.Unlock()
			return ErrClosed
		}
		limit := maxPendingPackets
		byteLimit := pendingByteLimit(s.delivery.allowance(), (s.delivery.mobile.enabled && !s.server) || (s.delivery.latencyFirst && !s.delivery.mobile.enabled))
		if priority {
			limit += controlReserve
			byteLimit = maxPendingBytes + interactiveReserveBytes
			if f.kind != frameData {
				// Protocol credit/reset/reclamation must survive even a full
				// interactive reserve as well as a full bulk queue.
				limit += controlReserve
				byteLimit += controlReserve * 1024
			}
		}
		room := len(s.pending) < limit && s.pendingBytes+len(plain)+headerSize+16 <= byteLimit
		if room && priority && f.kind == frameData {
			interactive := 0
			for _, p := range s.pending {
				if p.priority && p.kind == frameData {
					interactive++
				}
			}
			room = interactive < controlReserve
		}
		if room {
			wire, seq, err := s.cipher.seal(plain)
			if err == nil {
				responsive, setup := s.interactiveLaneLocked(f, priority)
				s.pending[seq] = &pendingPacket{wire: wire, priority: priority, kind: f.kind, stream: f.stream, offset: f.offset, payloadBytes: len(f.data), responsive: responsive, setup: setup}
				s.pendingBytes += len(wire)
				s.notifyLocked()
			}
			if !errors.Is(err, ErrCapacity) || !wait {
				s.mu.Unlock()
				return err
			}
		}
		change := s.changed
		s.mu.Unlock()
		if !wait {
			return ErrCapacity
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ctx.Done():
			return ErrClosed
		case <-change:
		}
	}
}

// These existing authenticated frames are required to release physical
// storage. They share the finite recovery reserve and precede ordinary packets
// when a mailbox has hit its independent message-count cap.
func storageControl(kind byte) bool {
	switch kind {
	case frameControlRead, frameControlCollected, frameStorageRecovered, frameStoragePressure, frameRetired, frameCollect, frameCollected, frameSegment:
		return true
	}
	return false
}

func negotiationControl(kind byte) bool {
	switch kind {
	case frameAccountSet, frameAccountSetAck, frameGrantUpdate, frameGrantAck, frameGrantDemand, frameAccountHealth:
		return true
	}
	return false
}

func (s *Session) dispatchLoop() {
	batch := make([]dispatchCandidate, 0, maxPendingPackets+controlReserve)
	var lastBulkStream uint32
	compact, _ := s.link.(*compactApplicationLink)
	ranks := make(map[uint64]dispatchRank, maxPendingPackets)
	used := make(map[uint32]int, maxStreams)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
		now := time.Now()
		clear(batch)
		batch = batch[:0]
		s.mu.Lock()
		s.delivery.mobile.reverseDemand = !s.server && s.delivery.mobile.enabled && !s.peerDemandAt.IsZero() && now.Sub(s.peerDemandAt) < 6*time.Second && s.peerBulkPending >= 128<<10
		if !s.delivery.mobile.reverseDemand {
			s.delivery.mobile.reverseHoldUntil = time.Time{}
			s.delivery.mobile.reverseCap = 0
		}
		s.delivery.mobile.progress(now, s.delivery.totalDelivered, s.delivery.bulkFlight)
		rto := min(8*time.Second, max(750*time.Millisecond, 2*s.rtt+4*s.variation))
		for seq, p := range s.pending {
			retry := retryAfter(p, rto)
			if s.delivery.mobile.enabled && s.delivery.mobile.draining && p.attempts > 0 && negotiationControl(p.kind) {
				retry = max(retry, 3*time.Second)
			}
			if p.sent.IsZero() || now.Sub(p.sent) >= retry || s.canRepairLocked(p) {
				batch = append(batch, dispatchCandidate{seq, p})
			}
		}
		s.mu.Unlock()
		// Scan once per wake, then order outside the session lock. Scanning
		// the entire map for every packet made a larger packet allowance
		// consume CPU and delay incoming credit/control under bulk load.
		slices.SortFunc(batch, func(a, b dispatchCandidate) int {
			ah := storageControl(a.packet.kind)
			bh := storageControl(b.packet.kind)
			if ah != bh {
				if ah {
					return -1
				}
				return 1
			}
			an, bn := negotiationControl(a.packet.kind), negotiationControl(b.packet.kind)
			if an != bn {
				if an {
					return -1
				}
				return 1
			}
			if a.packet.priority != b.packet.priority {
				if a.packet.priority {
					return -1
				}
				return 1
			}
			if compact != nil {
				af := compact.classFor(a.packet) == compactFeedbackClass
				bf := compact.classFor(b.packet) == compactFeedbackClass
				if af != bf {
					if af {
						return -1
					}
					return 1
				}
			}
			if a.packet.responsive != b.packet.responsive {
				if a.packet.responsive {
					return -1
				}
				return 1
			}
			return cmp.Compare(a.sequence, b.sequence)
		})
		fairBulkOrder(batch, lastBulkStream, ranks, used)
		sent := 0
		// An unavailable ordinary control carrier must not hold up a fresh
		// interactive publication on its independent writer. Preserve bulk
		// backpressure and retry the blocked control path on the next wake.
		controlBlocked := false
		var blockedCompactClass [compactClassCount]bool
		fast, hasFast := s.link.(interface {
			SendInteractive(context.Context, []byte) error
		})
		for _, next := range batch {
			if sent >= 32 {
				break
			}
			s.mu.Lock()
			selected := next.packet
			if s.pending[next.sequence] != selected {
				s.mu.Unlock()
				continue
			}
			interactive := selected.priority && selected.attempts == 0 &&
				(selected.kind == frameData || selected.kind == frameOpen || selected.kind == frameOpenOK || selected.kind == framePing || selected.kind == framePong)
			negotiation := negotiationControl(selected.kind)
			class := compactControlClass
			if compact != nil {
				class = compact.classFor(selected)
				if blockedCompactClass[class] {
					s.mu.Unlock()
					continue
				}
			}
			if controlBlocked && !interactive && !negotiation {
				s.mu.Unlock()
				if !selected.priority {
					break
				}
				continue
			}
			if selected.kind == frameData && !selected.priority && selected.attempts == 0 && (s.delivery.mobile.enabled && s.delivery.mobile.draining || s.delivery.flight+len(selected.wire) > s.delivery.allowance()) {
				s.delivery.limited = true
				s.mu.Unlock()
				continue
			}
			if selected.kind == frameData && !selected.priority {
				at := time.Now()
				if selected.attempts > 0 && s.delivery.mobile.enabled && !s.delivery.mobile.permitBulkRetry(at) {
					s.mu.Unlock()
					continue
				}
				if !s.delivery.pacer.readyQuantum(len(selected.wire), s.delivery.pacingRate(at), at, s.delivery.mobile.enabled) {
					// Priority traffic was sorted first and remains immediate.
					s.mu.Unlock()
					break
				}
			}
			if selected.attempts >= 8 && time.Since(time.Unix(0, s.lastInbound.Load())) > 2*time.Minute {
				s.mu.Unlock()
				s.fail(errors.New("MAILSTREAM_DELIVERY_TIMEOUT"))
				return
			}
			wire, priority := selected.wire, selected.priority
			early := s.canRepairLocked(selected) && time.Since(selected.sent) < retryAfter(selected, rto)
			// Another repair in this batch may have consumed the credit.
			if selected.attempts > 0 && !early && time.Since(selected.sent) < retryAfter(selected, rto) {
				s.mu.Unlock()
				continue
			}
			s.mu.Unlock()
			var err error
			started := time.Now()
			maintenance, storage := s.link.(interface {
				SendHousekeeping(context.Context, []byte) error
			})
			if compact != nil {
				err = compact.sendRecord(s.ctx, selected, class)
			} else if early {
				if repair, ok := s.link.(interface {
					SendRepair(context.Context, []byte) error
				}); ok {
					err = repair.SendRepair(s.ctx, wire)
				} else {
					err = ErrCapacity
				}
			} else if storage && (storageControl(selected.kind)) {
				err = maintenance.SendHousekeeping(s.ctx, wire)
			} else if path, ok := s.link.(interface {
				SendNegotiation(context.Context, []byte) error
			}); ok && negotiation {
				err = path.SendNegotiation(s.ctx, wire)
			} else if feedback, ok := s.link.(interface {
				SendFeedback(context.Context, []byte) error
			}); ok && selected.kind == frameWindow {
				err = feedback.SendFeedback(s.ctx, wire)
			} else if path, ok := s.link.(interface {
				SendResponsive(context.Context, []byte) error
			}); ok && interactive && selected.responsive {
				err = path.SendResponsive(s.ctx, wire)
			} else if path, ok := s.link.(interface {
				SendSetup(context.Context, []byte) error
			}); ok && interactive && selected.setup {
				err = path.SendSetup(s.ctx, wire)
			} else if interactive && hasFast {
				err = fast.SendInteractive(s.ctx, wire)
			} else {
				err = s.link.Send(s.ctx, wire, priority)
			}
			if errors.Is(err, errCompactWorkPending) {
				continue
			}
			if errors.Is(err, ErrCapacity) {
				if compact != nil {
					blockedCompactClass[class] = true
					continue
				}
				if early {
					continue
				}
				if hasFast && priority && !interactive {
					controlBlocked = true
					continue
				}
				break
			}
			if err != nil {
				s.fail(err)
				return
			}
			if observer, ok := s.link.(interface {
				TrackStream(SessionID, uint64, uint32)
			}); ok {
				observer.TrackStream(s.cipher.id, next.sequence, selected.stream)
			}
			s.mu.Lock()
			if selected.kind == frameData && !selected.priority {
				lastBulkStream = selected.stream
				s.delivery.pacer.admitted(len(wire))
				if selected.attempts > 0 {
					s.retransmittedBulkBytes += uint64(len(wire))
					if s.delivery.mobile.enabled {
						s.delivery.mobile.noteBulkRetry(time.Now())
					}
				}
			}
			if early {
				s.repairCredit -= len(wire)
				s.repairAdmitted++
				s.repairBytes += uint64(len(wire))
			}
			if p := s.pending[next.sequence]; p == selected {
				if p.attempts > 0 {
					p.repairRequested = false
					p.earlyRepaired = p.earlyRepaired || early
				}
				if p.attempts == 0 && p.kind == frameData {
					p.deliveryMark = s.delivery.sent(len(p.wire), started, !p.priority)
				}
				if p.attempts != 0 {
					s.retransmissions++
				}
				p.sent = started
				p.attempts++
			}
			s.mu.Unlock()
			sent++
		}
	}
}

func (s *Session) receiveLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case wire := <-s.input:
			plain, seq, err := s.cipher.open(wire)
			if err != nil {
				continue
			} // unrelated/unauthenticated mail is not a peer failure
			f, err := decodeFrame(plain)
			if err != nil {
				s.fail(err)
				return
			}
			if confirmed, ok := s.link.(interface{ ConfirmPeer([]byte) }); ok {
				confirmed.ConfirmPeer(wire)
			}
			// Replayed ciphertext cannot prolong an abandoned server session's
			// physical connection reservation. This is a lifetime lease, not CC.
			if seq > s.highest {
				s.highest = seq
				s.lastInbound.Store(time.Now().UnixNano())
			}
			if f.kind == frameAccountPing || f.kind == frameAccountPong {
				s.handleAccountProbe(f, seq)
				continue
			}
			if f.kind == frameReceipt {
				acknowledged, decodeErr := v160.DecodeReceipts(f.data)
				if f.stream != 0 || f.offset != 0 || decodeErr != nil || len(acknowledged) > 32 {
					s.fail(ErrProtocol)
					return
				}
				if err := s.applyReceipts(acknowledged); err != nil {
					s.fail(err)
					return
				}
				continue
			}
			// ACK traffic has its own nonces and can overtake an old DATA
			// packet by more than a cache's width. Eviction must not discard
			// legitimate outstanding DATA. Stream operations are idempotent
			// after this bounded duplicate cache rolls.
			bulk := f.kind == frameData && len(f.data) > 4096
			if !s.receipts.canAccept(seq, bulk) {
				s.receiptRefusals.Add(1)
				continue
			}
			duplicate := s.seenValid[seq%replaySlots] && s.seen[seq%replaySlots] == seq
			if !duplicate {
				if err = s.apply(f); errors.Is(err, ErrCapacity) {
					continue
				} else if err != nil {
					s.fail(fmt.Errorf("MAILSTREAM_FRAME_%d: %w", f.kind, err))
					return
				}
				s.seen[seq%replaySlots], s.seenValid[seq%replaySlots] = seq, true
				s.highest = max(s.highest, seq)
			}
			if !s.receipts.offer(receiptRequest{sequence: seq, bulk: bulk}) {
				// Only this owner adds entries; a consumer cannot exhaust
				// capacity after canAccept. Treat divergence as an invariant failure.
				s.fail(ErrProtocol)
				return
			}
		}
	}
}

func (s *Session) applyReceipts(acknowledged []uint64) error {
	var firstAttempts []uint64
	var creditErr error
	s.mu.Lock()
	for _, id := range acknowledged {
		p := s.pending[id]
		if p == nil {
			continue
		}
		if p.kind == frameData && p.attempts > 0 {
			if !p.priority {
				s.repairCredit = min(4*maxWire, s.repairCredit+len(p.wire)/16)
			}
			if p.repairRequested {
				s.repairCancelled++
			}
			if p.earlyRepaired {
				s.repairAckAfter++
			}
			sample := time.Duration(0)
			if p.attempts == 1 {
				sample = time.Since(p.sent)
			}
			s.delivery.delivered(len(p.wire), sample, time.Now(), !p.priority, p.deliveryMark)
		}
		if p.attempts == 1 && !p.sent.IsZero() {
			if !negotiationControl(p.kind) {
				firstAttempts = append(firstAttempts, id)
			}
			sample := time.Since(p.sent)
			if p.kind == framePing || p.kind == framePong {
				s.delivery.observeInteractive(sample, time.Now())
			}
			if s.rtt == 0 {
				s.rtt, s.variation = sample, sample/2
			} else {
				delta := s.rtt - sample
				if delta < 0 {
					delta = -delta
				}
				s.variation = (3*s.variation + delta) / 4
				s.rtt = (7*s.rtt + sample) / 8
			}
		}
		s.pendingBytes -= len(p.wire)
		if p.kind == frameWindow && s.windows != nil {
			s.windows.release(p.stream)
		}
		if p.kind == frameReset {
			creditErr = errors.Join(creditErr, s.releaseTerminalLocked(p.stream))
		}
		delete(s.pending, id)
	}
	s.notifyLocked()
	s.mu.Unlock()
	if creditErr != nil {
		return creditErr
	}
	if evidence, ok := s.link.(interface {
		AcknowledgeBatchEvidence(SessionID, []uint64, []uint64) error
	}); ok {
		if err := evidence.AcknowledgeBatchEvidence(s.cipher.id, acknowledged, firstAttempts); err != nil {
			return err
		}
	} else if batchStorage, ok := s.link.(interface {
		AcknowledgeBatch(SessionID, []uint64) error
	}); ok {
		if err := batchStorage.AcknowledgeBatch(s.cipher.id, acknowledged); err != nil {
			return err
		}
	} else if storage, ok := s.link.(StorageLink); ok {
		for _, id := range acknowledged {
			if err := storage.Acknowledge(s.cipher.id, id); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Session) apply(f frame) error {
	if f.kind == frameGap {
		return s.acceptGap(f)
	}
	if f.kind == frameAccountHealth {
		return s.applyAccountHealth(f)
	}
	if f.kind == frameGrantUpdate || f.kind == frameGrantAck {
		return s.applyGrantFrame(f)
	}
	if f.kind == frameAccountSet || f.kind == frameAccountSetAck {
		return s.applyAccountSet(f)
	}
	if f.kind == frameControlRead || f.kind == frameControlCollected || f.kind == frameStorageRecovered || f.kind == frameStoragePressure {
		if maintenance, ok := s.link.(maintenanceLink); ok {
			return maintenance.applyMaintenance(s.cipher.id, f)
		}
		return ErrProtocol
	}
	if f.kind == frameRouteReady {
		if f.stream != 0 || f.offset != 0 || len(f.data) != 0 {
			return ErrProtocol
		}
		return nil
	}
	if f.kind == frameSegment {
		if f.stream != 0 || f.offset > uint64(^uint32(0)) || len(f.data) < 5 || !validIdentity(string(f.data[:len(f.data)-4])) {
			return ErrProtocol
		}
		if storage, ok := s.link.(StorageLink); ok {
			return storage.ConfirmRoute(Retirement{Session: s.cipher.id, Account: string(f.data[:len(f.data)-4]), Generation: uint32(f.offset), Slot: binary.BigEndian.Uint32(f.data[len(f.data)-4:])})
		}
		return ErrProtocol
	}
	if f.kind == frameRetired || f.kind == frameCollect || f.kind == frameCollected {
		if f.stream != 0 || f.offset > uint64(^uint32(0)) || !validIdentity(string(f.data)) {
			return ErrProtocol
		}
		storage, ok := s.link.(StorageLink)
		if !ok {
			return ErrProtocol
		}
		r := Retirement{Session: s.cipher.id, Account: string(f.data), Generation: uint32(f.offset)}
		switch f.kind {
		case frameRetired:
			return storage.ConfirmRetired(r)
		case frameCollect:
			return storage.RequestCollection(r)
		case frameCollected:
			return storage.ConfirmCollection(r)
		}
	}
	if f.kind == framePing || f.kind == framePong {
		if f.stream != 0 || (len(f.data) != 0 && !((f.kind == framePing && s.server && len(f.data) == senderDemandSize) || (f.kind == framePong && !s.server && f.offset&bearerDemand != 0 && len(f.data) == 17))) {
			return ErrProtocol
		}
		if f.kind == framePing {
			if len(f.data) > 0 {
				if err := s.observeSenderDemand(f.offset, f.data, time.Now()); err != nil {
					return err
				}
			}
			s.observePeerBearer(f.offset)
			var data []byte
			if s.server && f.offset&bearerMarker != 0 && f.offset&bearerDemand != 0 {
				s.mu.Lock()
				data = make([]byte, 17)
				binary.BigEndian.PutUint64(data, min(s.bulkOutstanding, uint64(max(0, s.pendingBytes))))
				binary.BigEndian.PutUint64(data[8:], s.delivery.totalDelivered)
				if s.delivery.mobile.draining {
					data[16] = 1
				}
				s.mu.Unlock()
			}
			return s.trySend(frame{kind: framePong, offset: f.offset, data: data}, true)
		}
		s.mu.Lock()
		if pong := s.pings[f.offset]; pong != nil {
			if len(f.data) == 17 && f.offset&bearerSeqMask > s.peerDemandSequence {
				s.peerDemandSequence = f.offset & bearerSeqMask
				s.peerBulkPending = binary.BigEndian.Uint64(f.data)
				s.peerBulkDelivered = binary.BigEndian.Uint64(f.data[8:])
				s.peerDemandAt = time.Now()
				s.peerDraining = f.data[16] != 0
			}
			close(pong)
			delete(s.pings, f.offset)
		}
		s.mu.Unlock()
		return nil
	}
	if f.kind == frameReset && f.offset != 0 && (s.server || !validOpenFailure(f.offset) || len(f.data) != 0) {
		return ErrProtocol
	}
	if f.stream == 0 || f.stream%2 == 0 {
		return ErrProtocol
	}
	if f.stream > 131071 {
		return ErrProtocol
	}
	s.mu.Lock()
	stream := s.streams[f.stream]
	closed := s.closedStreams[f.stream]
	if stream == nil && f.kind == frameReset && closed == nil {
		s.closedStreams[f.stream] = &terminalStream{state: closedAbort}
	}
	if closed != nil {
		err := s.closedFrameLocked(closed, f)
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()
	if f.kind == frameOpen {
		if !s.server || f.offset != 0 || len(f.data) == 0 || len(f.data) > 256 {
			return ErrProtocol
		}
		if _, _, err := net.SplitHostPort(string(f.data)); err != nil {
			return ErrProtocol
		}
		if stream != nil {
			return nil
		}
		s.mu.Lock()
		if len(s.streams) >= maxStreams {
			s.mu.Unlock()
			// A close RESET can cross a new OPEN. Withhold its receipt
			// until a slot frees instead of aborting the new connection.
			return ErrCapacity
		}
		stream = newStream(s, f.stream)
		s.streams[f.stream] = stream
		s.mu.Unlock()
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.serveStream(stream, string(f.data)) }()
		return nil
	}
	if stream == nil {
		if f.kind == frameReset {
			return nil
		}
		return s.trySend(frame{kind: frameReset, stream: f.stream}, true)
	}
	return stream.accept(f)
}

func (s *Session) serveStream(stream *Stream, target string) {
	ctx, cancel := context.WithCancel(stream.ctx)
	defer cancel()
	dialTimeout := time.AfterFunc(10*time.Second, cancel)
	s.exitOpens.attempts.Add(1)
	conn, err := s.dial(WithCellularExit(ctx, s.mobileBearer.Load()), "tcp", target)
	dialCompleted := dialTimeout.Stop()
	if err == nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		} else if conn == nil {
			err = ErrExitConnect
		}
	}
	s.exitOpens.record(err, !dialCompleted, ctx.Err())
	if err != nil || !dialCompleted {
		if conn != nil {
			conn.Close()
		}
		stream.closeWithReason(ClassifyOpenFailure(err, !dialCompleted, ctx.Err()))
		return
	}
	defer conn.Close()
	// An established exit socket must end on stream reset or session
	// replacement, including when one bridge leg already reached FIN.
	stopClose := context.AfterFunc(ctx, func() { conn.Close() })
	defer stopClose()
	if err = s.send(s.ctx, frame{kind: frameOpenOK, stream: stream.id}, true); err != nil {
		stream.Close()
		return
	}
	stream.markOpen()
	bridge(stream, conn)
	stream.Close()
}

func (s *Session) OpenTCP(ctx context.Context, target string) (net.Conn, error) {
	if s.server || len(target) > 256 {
		return nil, ErrProtocol
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		return nil, ErrProtocol
	}
	waited := false
	for {
		if err := s.ensurePeerBearer(ctx); err != nil {
			return nil, err
		}
		s.mu.Lock()
		if s.bearerAdvertised && s.bearerAckEpoch != s.bearerEpoch {
			s.mu.Unlock()
			continue
		}
		if err := ctx.Err(); err != nil {
			s.mu.Unlock()
			return nil, err
		}
		if s.err != nil {
			err := s.err
			s.mu.Unlock()
			return nil, err
		}
		if s.nextStream > 131071 {
			s.openRefusals.Add(1)
			s.mu.Unlock()
			return nil, ErrCapacity
		}
		if len(s.streams) < maxStreams {
			break
		}
		if !waited {
			s.openWaits.Add(1)
			waited = true
		}
		change := s.changed
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.ctx.Done():
			return nil, ErrClosed
		case <-change:
		}
	}
	stream := newStream(s, s.nextStream)
	s.nextStream += 2
	s.streams[stream.id] = stream
	s.mu.Unlock()
	if err := s.send(ctx, frame{kind: frameOpen, stream: stream.id, data: []byte(target)}, true); err != nil {
		stream.Close()
		return nil, err
	}
	select {
	case <-ctx.Done():
		stream.Close()
		return nil, ctx.Err()
	case <-s.ctx.Done():
		return nil, ErrClosed
	case <-stream.opened:
	}
	stream.mu.Lock()
	err := stream.err
	stream.mu.Unlock()
	if err != nil {
		stream.Close()
		return nil, err
	}
	return stream, nil
}

func (s *Session) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	s.mu.Lock()
	if len(s.pings) >= 64 {
		s.mu.Unlock()
		return 0, ErrCapacity
	}
	s.nextPing++
	id := s.nextPing
	epoch := s.bearerEpoch
	if !s.server && s.bearerAdvertised {
		id = bearerPingToken(id, s.delivery.mobile.enabled)
		if s.delivery.mobile.enabled {
			id |= bearerDemand
		}
	}
	done := make(chan struct{})
	s.pings[id] = done
	carrier, report := s.link.(*IMAPLink)
	report = report && !s.server
	var demand SenderDemand
	if report {
		demand = s.senderDemandLocked()
	}
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pings, id); s.mu.Unlock() }()
	var data []byte
	if report {
		demand.Queued = carrier.queuedUploadMIME(s.cipher.id)
		data = demand.encode()
	}
	if err := s.send(ctx, frame{kind: framePing, offset: id, data: data}, true); err != nil {
		return 0, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.ctx.Done():
		return 0, ErrClosed
	case <-done:
		if id&bearerMarker != 0 {
			s.mu.Lock()
			if s.bearerEpoch == epoch {
				s.bearerAckEpoch = epoch
			}
			s.mu.Unlock()
		}
		return time.Since(start), nil
	}
}

type Snapshot struct {
	BulkDelivered              uint64           `json:"bulk_delivered_bytes"`
	ReceivedPayload            uint64           `json:"received_payload_bytes"`
	PeerBulkPending            uint64           `json:"peer_bulk_pending_bytes"`
	PeerBulkDelivered          uint64           `json:"peer_bulk_delivered_bytes"`
	PeerUpload                 SenderDemand     `json:"peer_upload"`
	PeerUploadFresh            bool             `json:"peer_upload_fresh"`
	PeerDemandFresh            bool             `json:"peer_demand_fresh"`
	PeerDraining               bool             `json:"peer_draining"`
	MobilePacing               bool             `json:"mobile_pacing"`
	ConstrainedByDelay         bool             `json:"constrained_by_delay,omitempty"`
	MobileDraining             bool             `json:"mobile_draining"`
	ExitOpens                  ExitOpenSnapshot `json:"exit_opens"`
	BulkPacingRateBPS          int64            `json:"bulk_pacing_bytes_per_second"`
	BulkPacingDeferrals        uint64           `json:"bulk_pacing_deferrals"`
	InteractiveReceiptRTTMS    int64            `json:"interactive_receipt_rtt_ms"`
	InteractiveReceiptMinRTTMS int64            `json:"interactive_receipt_min_rtt_ms"`
	InteractiveQueueLimited    bool             `json:"interactive_queue_limited"`
	HomeQueueLimits            uint64           `json:"home_queue_limits,omitempty"`
	BulkSaturatedMinRTTMS      int64            `json:"bulk_saturated_round_rtt_ms"`
	BulkDeliveryHorizonMS      int64            `json:"bulk_delivery_horizon_ms"`
	BulkSmoothedRTTMS          int64            `json:"bulk_receipt_rtt_ms"`
	BulkReceiptRTTMS           int64            `json:"bulk_receipt_min_rtt_ms"`
	BulkDeliveryRateBPS        int64            `json:"bulk_delivery_bytes_per_second"`
	BulkWindowLimited          bool             `json:"bulk_window_limited"`
	OpenRefusals               uint64           `json:"open_refusals"`
	OpenWaits                  uint64           `json:"open_capacity_waits"`
	Streams                    int              `json:"streams"`
	PendingPackets             int              `json:"pending_packets"`
	PendingBytes               int              `json:"pending_bytes"`
	UnsentBulkBytes            int              `json:"unsent_bulk_wire_bytes"`
	DeliveryRTTMS              int64            `json:"delivery_rtt_ms"`
	Closed                     bool             `json:"closed"`
	Failure                    string           `json:"failure,omitempty"`
	ReceiptBackpressure        uint64           `json:"receipt_backpressure"`
	ReceiptQueueRefusals       uint64           `json:"receipt_queue_refusals"`
	ReceiptQueueDepth          int              `json:"receipt_queue_depth"`
	RetransmittedBulkBytes     uint64           `json:"retransmitted_bulk_wire_bytes"`
	Retransmissions            uint64           `json:"retransmissions"`
	BulkOutstanding            uint64           `json:"bulk_outstanding_bytes"`
	ReceiveBuffered            int64            `json:"receive_buffered_bytes"`
	ReadyBuffered              int64            `json:"reassembly_ready_bytes"`
	GapBuffered                int64            `json:"reassembly_gap_blocked_bytes"`
	ConsumedPayload            uint64           `json:"consumed_payload_bytes"`
	DuplicatePayload           uint64           `json:"duplicate_payload_bytes"`
	GapOpened                  uint64           `json:"reassembly_gaps_opened"`
	GapResolved                uint64           `json:"reassembly_gaps_resolved"`
	GapAborted                 uint64           `json:"reassembly_gaps_aborted"`
	GapWaitNS                  uint64           `json:"reassembly_resolved_gap_wait_ns"`
	GapReportsSent             uint64           `json:"gap_reports_sent"`
	RepairRequests             uint64           `json:"repair_records_requested"`
	RepairAdmitted             uint64           `json:"repair_records_admitted"`
	RepairWireBytes            uint64           `json:"repair_wire_bytes"`
	RepairCancelled            uint64           `json:"repair_cancelled_by_receipt"`
	RepairAckAfter             uint64           `json:"repair_acknowledged_after_admission"`
	DeliveryFlight             int              `json:"delivery_flight_bytes"`
	DeliveryWindow             int              `json:"delivery_window_bytes"`
}

func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := Snapshot{BulkDelivered: s.delivery.totalDelivered, ReceivedPayload: s.receivedPayload.Load(), ExitOpens: s.exitOpens.snapshot(), BulkPacingRateBPS: int64(s.delivery.pacingRate(time.Now())), BulkPacingDeferrals: s.delivery.pacer.deferrals, InteractiveReceiptRTTMS: s.delivery.controlRTT.Milliseconds(), InteractiveReceiptMinRTTMS: s.delivery.controlBase.Milliseconds(), InteractiveQueueLimited: time.Now().Before(s.delivery.controlSlowUntil), BulkSaturatedMinRTTMS: s.delivery.saturatedBase.Milliseconds(), BulkDeliveryHorizonMS: s.delivery.horizon.Milliseconds(), BulkSmoothedRTTMS: s.delivery.bulkRTT.Milliseconds(), BulkReceiptRTTMS: s.delivery.base.Milliseconds(), BulkDeliveryRateBPS: int64(s.delivery.rate), BulkWindowLimited: s.delivery.limited && s.delivery.flight+maxPayload > s.delivery.allowance(), OpenRefusals: s.openRefusals.Load(), OpenWaits: s.openWaits.Load(), Streams: len(s.streams), PendingPackets: len(s.pending), PendingBytes: s.pendingBytes,
		DeliveryRTTMS: s.rtt.Milliseconds(), Closed: s.err != nil, BulkOutstanding: s.bulkOutstanding,
		ReceiveBuffered: s.receiveBuffered.Load(), ReadyBuffered: s.readyBuffered.Load(), GapBuffered: s.gapBuffered.Load(), ConsumedPayload: s.consumedPayload.Load(), DuplicatePayload: s.duplicatePayload.Load(), GapOpened: s.gapOpened.Load(), GapResolved: s.gapResolved.Load(), GapAborted: s.gapAborted.Load(), GapWaitNS: s.gapWaitNS.Load(), ReceiptBackpressure: s.receiptRetries.Load(), Retransmissions: s.retransmissions,
		DeliveryFlight: s.delivery.flight, DeliveryWindow: s.delivery.allowance(), HomeQueueLimits: s.delivery.homeQueueLimits}
	for _, p := range s.pending {
		if p.kind == frameData && !p.priority && p.attempts == 0 {
			snapshot.UnsentBulkBytes += len(p.wire)
		}
	}
	if s.receipts != nil {
		snapshot.ReceiptQueueDepth = s.receipts.size()
	}
	snapshot.RetransmittedBulkBytes = s.retransmittedBulkBytes
	snapshot.ReceiptQueueRefusals = s.receiptRefusals.Load()
	snapshot.GapReportsSent = s.gapReportsSent.Load()
	snapshot.RepairRequests, snapshot.RepairAdmitted, snapshot.RepairWireBytes, snapshot.RepairCancelled, snapshot.RepairAckAfter = s.repairRequests, s.repairAdmitted, s.repairBytes, s.repairCancelled, s.repairAckAfter
	snapshot.PeerUploadFresh = !s.peerUploadAt.IsZero() && time.Since(s.peerUploadAt) < 5*time.Second
	if snapshot.PeerUploadFresh {
		snapshot.PeerUpload = s.peerUpload
	}
	snapshot.PeerDemandFresh = !s.peerDemandAt.IsZero() && time.Since(s.peerDemandAt) < 6*time.Second
	if snapshot.PeerDemandFresh {
		snapshot.PeerBulkPending = s.peerBulkPending
		snapshot.PeerBulkDelivered = s.peerBulkDelivered
		snapshot.PeerDraining = s.peerDraining
	}
	snapshot.MobilePacing = s.delivery.mobile.enabled
	snapshot.ConstrainedByDelay = s.bearerDelay.active
	snapshot.MobileDraining = s.delivery.mobile.draining
	if s.err != nil {
		snapshot.Failure = s.err.Error()
	}
	return snapshot
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
