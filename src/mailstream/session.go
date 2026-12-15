package mailstream

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"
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
	interactiveReserveBytes = controlReserve * (4096 + 13 + headerSize + 16)
	replaySlots             = 4096
)

type pendingPacket struct {
	sequence uint64
	prev, next *pendingPacket
	appQueued time.Time
	feedbackPlain []byte
	dnsFirst bool
	dnsDeadline time.Time
	deliveryMark deliveryMark
	wire         []byte
	priority     bool
	sent         time.Time
	attempts     int
	kind         byte
	stream       uint32
}

type Session struct {
	field atomic.Pointer[fieldCapture]
	app applicationProgress
	interactivePending int
	duplexInput        atomic.Int64
	interactiveBytes int
	feedbackEnabled atomic.Bool
	feedbackParallel atomic.Bool
	feedbackParallelOffered atomic.Uint64
	feedbackSeen atomic.Int64
	feedbackActivity atomic.Int64
	feedbackLeaseMS atomic.Int64
	feedbackBypassed atomic.Uint64
	feedbackExpired atomic.Uint64
	feedbackFailedBatch atomic.Uint64
	feedbackLocalPressure atomic.Uint64
	feedbackLimit atomic.Int32
	feedbackMu sync.Mutex
	feedbackQueue, feedbackConfirmations []dnsFeedbackCopy
	feedbackReceipts map[uint64]dnsReceiptFallback
	feedbackInput chan []dnsFeedbackRecord
	feedbackWake chan struct{}
	feedbackOffered, feedbackReceived, feedbackDropped, feedbackConfirmed, feedbackFallback, feedbackMailAvoided atomic.Uint64
	publicationMu       sync.Mutex // publication and receipt accounting must be ordered
	startupVerified     bool       // receive-loop owned; latch after first two-path proof
	capacitySequence    atomic.Uint64
	peerCapacity        atomic.Pointer[CapacityReport]
	grantUpdateMu       sync.Mutex
	grantVersion        uint64
	grantAck            atomic.Uint64
	grantRequests       chan grantRequest
	grantRequestVersion uint64      // receive owner only
	lastGrantMode       CarrierMode // send owner only: carrier mode last sent on a grant frame
	activeLimit         atomic.Int32
	accountSetMu        sync.Mutex
	accountSetVersion   uint64
	accountSetAck       atomic.Uint64
	ctx                 context.Context
	cancel              context.CancelFunc
	link                Link
	cipher              *cipherPair
	server              bool
	dial                func(context.Context, string, string) (net.Conn, error)
	mu                  sync.Mutex
	streams             map[uint32]*Stream
	closedStreams       map[uint32]*terminalStream
	bulkOutstanding     uint64
	receiveBuffered     atomic.Int64
	lastInbound         atomic.Int64
	nextStream          uint32
	pending             map[uint64]*pendingPacket
	order               dispatchOrder
	pendingBytes        int
	delivery            deliveryWindow
	changed             chan struct{}
	wake                chan struct{}
	input               chan []byte
	receipts            chan receiptRequest
	receiptRetries      atomic.Uint64
	openRefusals        atomic.Uint64
	openWaits           atomic.Uint64
	retransmissions     uint64
	seen                [replaySlots]uint64
	seenValid           [replaySlots]bool
	highest             uint64
	rtt, variation      time.Duration
	pings               map[uint64]chan struct{}
	nextPing            uint64
	accountPings        map[uint64]accountProbe
	readerHints atomic.Bool
	pathProbes map[uint64]pathProbePending
	pathResults chan PathProbeResult
	pathEcho chan pathEchoRequest
	err                 error
	wg                  sync.WaitGroup
}

func newSession(parent context.Context, link Link, cipher *cipherPair, server bool, dial func(context.Context, string, string) (net.Conn, error)) *Session {
	ctx, cancel := context.WithCancel(parent)
	if dial == nil {
		dial = publicDial
	}
	s := &Session{ctx: ctx, cancel: cancel, link: link, cipher: cipher, server: server, dial: dial, streams: map[uint32]*Stream{}, nextStream: 1, pending: map[uint64]*pendingPacket{}, changed: make(chan struct{}), wake: make(chan struct{}, 1), input: make(chan []byte, 512), receipts: make(chan receiptRequest, 1024), pings: map[uint64]chan struct{}{}}
	if _,ok:=link.(*IMAPLink);ok {
        if server {s.pathEcho=make(chan pathEchoRequest,pathProbeLimit);s.wg.Go(s.pathEchoLoop)} else {s.pathProbes=make(map[uint64]pathProbePending,pathProbeLimit);s.pathResults=make(chan PathProbeResult,2*pathProbeLimit)}
    }
    s.feedbackReceipts=make(map[uint64]dnsReceiptFallback)
	s.feedbackInput=make(chan []dnsFeedbackRecord,16)
	s.feedbackWake=make(chan struct{},1)
	s.feedbackLimit.Store(feedbackCompactMax)
	s.delivery.adaptive = true // Both directions use compression-safe bulk feedback.
	if _, ok := link.(*IMAPLink); rc35ControllerExperiment && ok { s.delivery.rc35=&rc35DeliveryController{} }
	s.closedStreams = map[uint32]*terminalStream{}
	s.lastInbound.Store(time.Now().UnixNano())
	// Sequence zero was the authenticated READY/READY_ACK. It must never
	// enter the application engine as a replayed session transition.
	s.seen[0], s.seenValid[0] = 0, true
	if server {
		if a, ok := sessionAuxiliary(link).(interface{ beginPeerSession(SessionID) }); ok {
			a.beginPeerSession(cipher.id)
		}
	}
	if !server {
		if sessionAuxiliary(link) != nil {
			s.wg.Go(s.reportDNSCapacity)
		}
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
	go func() { defer s.wg.Done(); s.receiveLoop() }()
	go func() { defer s.wg.Done(); s.dispatchLoop() }()
	go func() { defer s.wg.Done(); s.receiptLoop() }()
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
	s.wakeDispatchLocked()
}

func (s *Session) wakeDispatchLocked() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Session) send(ctx context.Context, f frame, priority bool) error {
	return s.enqueue(ctx, f, priority, true)
}
func (s *Session) trySend(f frame, priority bool) error { return s.enqueue(s.ctx, f, priority, false) }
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
		byteLimit := min(maxPendingBytes, 2*s.delivery.allowanceAt(time.Now()))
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
			room = s.interactiveRoomLocked(len(f.data), len(plain)+headerSize+16)
		}
		if room {
			wire, seq, err := s.cipher.seal(plain)
			if err == nil {
				packet:=&pendingPacket{wire:wire,priority:priority,kind:f.kind,stream:f.stream}
				// Probe DATA must remain on the ordinary mail carrier even after
				// future fast-packet eligibility is expanded. Metadata receipts
				// and windows retain the usual hybrid routing policy.
				stream:=s.streams[f.stream]
				if validDNSFeedback(f) && !(f.kind==frameData && stream!=nil && stream.mailProbe) {packet.feedbackPlain=plain}
				s.addPendingLocked(seq, packet, stream)
				// Admission consumes credit. Wake only the dispatcher.
				s.wakeDispatchLocked()
			}
			s.mu.Unlock()
			return err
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

type receiptRequest struct {
	sequence uint64
	bulk     bool
    background bool // receipt of an already-applied, noninteractive control frame
}

// Keep exact receipt identities; a duplicate does not consume another slot.
func mergeUnpublishedReceipt(batch []uint64, seq uint64) ([]uint64, bool) {
	if slices.Contains(batch, seq) || len(batch) >= maxReceiptEntries { return batch, false }
	return append(batch, seq), true
}

func (s *Session) receiptLoop() {
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()
	batch := make([]uint64, 0, maxReceiptEntries)
	var deadline time.Time
	var wire, dnsPlain []byte
	var dnsSeq uint64
	var receiptClass rc35ReceiptClass
	fallbackTick:=time.NewTicker(10*time.Millisecond)
	defer fallbackTick.Stop()
	mailReceipt:=func(body []byte)error {
		if feedback,ok:=s.link.(interface{SendFeedback(context.Context,[]byte)error});ok{return feedback.SendFeedback(s.ctx,body)}
		return s.link.Send(s.ctx,body,true)
	}
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if wire == nil {
			body := make([]byte, 8*len(batch))
			for n, seq := range batch {
				binary.BigEndian.PutUint64(body[n*8:], seq)
			}
			plain, err := (frame{kind: frameReceipt, data: body}).encode()
			if err != nil {
				return err
			}
			wire, dnsSeq, err = s.cipher.seal(plain)
			if err != nil {
				return err
			}
			dnsPlain=plain
			if !s.feedbackParallel.Load() && s.offerDNSFeedback(frameReceipt,dnsSeq,dnsPlain,wire) {
				wire,dnsPlain=nil,nil
				batch=batch[:0]
				receiptClass = rc35ReceiptClass{}
				return nil
			}
		}
		// Local queue pressure is not packet loss. Keep this bounded,
		// immutable receipt until a writer accepts it instead of forcing
		// the peer to retransmit already delivered application data.
		mail := func() error {
			if rc35UrgentReceiptsEnabled && receiptClass.urgentOnly() && !s.dnsFeedbackFresh() {
				if carrier, ok := s.link.(*IMAPLink); ok {
					s.mu.Lock()
					c := s.delivery.rc35
					tail := c != nil && c.provider.tail(time.Now())
					s.mu.Unlock()
					if tail { return carrier.Send(s.ctx, wire, true) }
				}
			}
			if feedback, ok := s.link.(interface {
				SendFeedback(context.Context, []byte) error
			}); ok {
				return feedback.SendFeedback(s.ctx, wire)
			}
			return s.link.Send(s.ctx, wire, true)
		}
		var err error
		if carrier, ok := s.link.(*IMAPLink); ok {
			err = carrier.sendHybrid(s.ctx, wire, frameReceipt, true, true, mail)
		} else {
			err = mail()
		}
		if errors.Is(err, ErrCapacity) {
			s.receiptRetries.Add(1)
			timer.Reset(2 * time.Millisecond)
			return nil
		}
		if err != nil {
			return err
		}
		if s.feedbackParallel.Load() {s.offerDNSFeedback(frameReceipt,dnsSeq,dnsPlain,wire)}
		wire,dnsPlain=nil,nil
		batch = batch[:0]
		receiptClass = rc35ReceiptClass{}
		return nil
	}
	for {
		input := s.receipts
		// ErrCapacity on plain IMAP means no carrier accepted the ciphertext.
		// Keep collecting exact receipts up to the existing wire cap instead
		// of freezing a tiny batch while the receive loop builds queue debt.
		// A DNS-owned/fallback batch is already removed from this accumulator.
		carrier, plainMail := s.link.(*IMAPLink)
		canMerge := plainMail && !carrier.auxConfigured()
		if len(batch) >= maxReceiptEntries || (wire != nil && !canMerge) { input = nil }
		select {
		case <-s.ctx.Done():
			return
		case <-fallbackTick.C:
			if err:=s.flushDNSReceiptFallbacks(mailReceipt);err!=nil{s.fail(err);return}
		case request := <-input:
			now := time.Now()
            deferable:=request.bulk
            if rc35BackgroundReceiptsEnabled && request.background && !s.dnsFeedbackFresh() {
                s.mu.Lock()
                if c:=s.delivery.rc35;c!=nil && c.provider.tail(now) {deferable=true}
                s.mu.Unlock()
            }
			if len(batch) == 0 {
				delay := 2 * time.Millisecond
				if deferable {
					delay = 8 * time.Millisecond
					if s.dnsFeedbackFresh() {delay=12*time.Millisecond} else if rc35AckBatchEnabled {
                        s.mu.Lock()
                        if c:=s.delivery.rc35;c!=nil {delay=rc35ReceiptBatchDelay(c.provider,now,delay)}
                        s.mu.Unlock()
                    }
				}
				deadline = now.Add(delay)
				timer.Reset(delay)
			} else if !deferable {
				// Urgent receipts always preempt a deferable batch.
				// Sparse batches that do not fit DNS retain the ordinary mail path.
				deadline = minTime(deadline, now.Add(2*time.Millisecond))
				timer.Reset(max(0, time.Until(deadline)))
			}
			var added bool
			batch, added = mergeUnpublishedReceipt(batch, request.sequence)
			if added { receiptClass.add(request) }
			if added && wire != nil {
				// Seal a changed, never-admitted batch with a fresh nonce. Never
				// mutate ciphertext owned by a carrier or DNS fallback.
				wire, dnsPlain = nil, nil
			}
			if len(batch) == maxReceiptEntries {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				if err := flush(); err != nil {
					s.fail(err)
					return
				}
			}
		case <-timer.C:
			if err := flush(); err != nil {
				s.fail(err)
				return
			}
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
	case frameAccountSet, frameAccountSetAck, frameGrantUpdate, frameGrantAck, frameAccountHealth, frameCapacityReport:
		return true
	}
	return false
}

func (s *Session) dispatchLoop() {
	batch := make([]*pendingPacket, 0, maxPendingPackets+2*controlReserve)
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
		rto := min(8*time.Second, max(750*time.Millisecond, 2*s.rtt+4*s.variation))
		batch = s.dueLocked(batch, now, rto)
		s.mu.Unlock()
		sent := 0
		// An unavailable ordinary control carrier must not hold up a fresh
		// interactive publication on its independent writer. Preserve bulk
		// backpressure and retry the blocked control path on the next wake.
		controlBlocked := false
		fast, hasFast := s.link.(interface {
			SendInteractive(context.Context, []byte) error
		})
		for _, selected := range batch {
			if sent >= 32 {
				break
			}
			s.mu.Lock()
			if s.pending[selected.sequence] != selected {
				s.mu.Unlock()
				continue
			}
			interactive := selected.priority && selected.attempts == 0 &&
				(selected.kind == frameData || selected.kind == frameOpen || selected.kind == frameOpenOK || selected.kind == framePing || selected.kind == framePong)
			negotiation := negotiationControl(selected.kind)
			if controlBlocked && !interactive && !negotiation && !(selected.attempts==0 && len(selected.feedbackPlain)>0 && s.dnsFeedbackFresh()) {
				s.mu.Unlock()
				if !selected.priority {
					break
				}
				continue
			}
			if selected.kind == frameData && !selected.priority && selected.attempts == 0 && s.delivery.flight+len(selected.wire) > s.publicationLimit(time.Now()) {
				s.delivery.limited = true
				s.mu.Unlock()
				continue
			}
			expanded := false
			if selected.kind == frameData && !selected.priority {
				at := time.Now()
				// Measured delivery pacing also runs on fixed IMAP. Choose the
				// negotiated container size before charging the pacing quantum.
				link, imap := s.link.(*IMAPLink)
				allowExpansion := selected.attempts == 0 && (!imap || link.adaptiveAccounts.Load())
				var ready bool
				expanded, ready = s.delivery.pacedPublication(len(selected.wire), allowExpansion, at)
				if !ready {
					if s.delivery.rc35 != nil {
						s.delivery.rc35.demand = true
						s.delivery.rc35.pacingLimited = true
					}
					// Priority traffic was sorted first and remains immediate.
					s.mu.Unlock()
					if imap {
						link.closePacedTurn(s.cipher.id)
					}
					break
				}
			}
			if selected.attempts >= 8 && time.Since(time.Unix(0, s.lastInbound.Load())) > 2*time.Minute {
				s.mu.Unlock()
				s.fail(errors.New("MAILSTREAM_DELIVERY_TIMEOUT"))
				return
			}
			wire, priority := selected.wire, selected.priority
			s.mu.Unlock()
			s.publicationMu.Lock()
			started := time.Now()
			mail := func() error {
				maintenance, storage := s.link.(interface {
					SendHousekeeping(context.Context, []byte) error
				})
				if storage && storageControl(selected.kind) {
					return maintenance.SendHousekeeping(s.ctx, wire)
				}
				if path, ok := s.link.(interface {
					SendNegotiation(context.Context, []byte) error
				}); ok && negotiation {
					return path.SendNegotiation(s.ctx, wire)
				}
				if feedback, ok := s.link.(interface {
					SendFeedback(context.Context, []byte) error
				}); ok && selected.kind == frameWindow {
					return feedback.SendFeedback(s.ctx, wire)
				}
				if interactive && hasFast {
					return fast.SendInteractive(s.ctx, wire)
				}
				if aux, ok := s.link.(*AuxiliaryLink); ok {
					if selected.kind != frameData {
						return aux.SendFeedback(s.ctx, wire)
					}
					if priority {
						return aux.Carrier.TrySend(s.ctx, wire, AuxiliaryInteractive)
					}
				}
				if link, ok := s.link.(*IMAPLink); ok && expanded {
					_, err := link.enqueueMail(s.ctx, wire, nil, false, mailWork{expanded: true})
					return err
				}
				return s.link.Send(s.ctx, wire, priority)
			}
			var err error
			var lease time.Duration
			parallel:=s.feedbackParallel.Load()
			if !parallel && selected.attempts==0 && len(selected.feedbackPlain)>0 {lease=s.offerDNSFeedbackLease(selected.kind,selected.sequence,selected.feedbackPlain,wire)}
			dnsFirst:=lease>0
			if !dnsFirst {
				if selected.dnsFirst {s.cancelDNSFeedback(selected.sequence)}
				if carrier,ok:=s.link.(*IMAPLink);ok {err=carrier.sendHybrid(s.ctx,wire,selected.kind,priority,selected.attempts==0,mail)} else {err=mail()}
			}
			if errors.Is(err, ErrCapacity) {
				s.publicationMu.Unlock()
				if hasFast && priority && !interactive {
					controlBlocked = true
					continue
				}
				break
			}
			if err != nil {
				s.publicationMu.Unlock()
				s.fail(err)
				return
			}
			if parallel && selected.attempts==0 && len(selected.feedbackPlain)>0 {
				s.offerDNSFeedback(selected.kind,selected.sequence,selected.feedbackPlain,wire)
			}
			if selected.dnsFirst && !dnsFirst {s.feedbackFallback.Add(1)}
			if observer, ok := s.link.(interface {
				TrackStream(SessionID, uint64, uint32)
			}); ok && !dnsFirst {
				observer.TrackStream(s.cipher.id, selected.sequence, selected.stream)
			}
			s.mu.Lock()
			if selected.kind == frameData && !selected.priority {
				s.delivery.pacer.admitted(len(wire))
			}
			if p := s.pending[selected.sequence]; p == selected {
				if p.attempts == 0 && p.kind == frameData {
					p.deliveryMark = s.delivery.sent(len(p.wire), started, !p.priority)
				}
				if p.attempts != 0 {
					s.retransmissions++
				}
				p.sent = started
				p.dnsFirst=dnsFirst
				if dnsFirst {p.dnsDeadline=started.Add(lease)}
				p.attempts++
			}
			s.mu.Unlock()
			s.publicationMu.Unlock()
			sent++
		}
	}
}

func (s *Session) receiveLoop() {
	var acknowledged smallReceipts
	var dnsBatch []dnsFeedbackRecord
	for {
		var plain,wire []byte
		var seq uint64
		var err error
		fromDNS:=false
		if len(dnsBatch)==0 {
			select {
			case <-s.ctx.Done():return
			case dnsBatch=<-s.feedbackInput:
			case wire=<-s.input:
				plain,seq,err=s.cipher.open(wire)
				if err!=nil {continue}
			}
		}
		if len(dnsBatch)>0 {
			r:=dnsBatch[0]
			dnsBatch=dnsBatch[1:]
			if len(r.plain)==0 {s.confirmDNSReceipt(r.seq);continue}
			plain,seq,fromDNS=r.plain,r.seq,true
		}
		{
			f, err := decodeFrame(plain)
			if err != nil {
				s.fail(err)
				return
			}
			if carrier, ok := s.link.(*IMAPLink); ok && carrier.adaptiveAccounts.Load() {
				if f.kind == frameRouteReady {
					if s.handleReadyRoute(carrier, f, seq) && seq > s.highest {
						s.highest = seq
						s.lastInbound.Store(time.Now().UnixNano())
					}
					continue
				}
			} else if confirmed, ok := s.link.(interface{ ConfirmPeer([]byte) }); ok && !fromDNS {
				confirmed.ConfirmPeer(wire)
			}
			// Replayed ciphertext cannot prolong an abandoned server session's
			// physical connection reservation. This is a lifetime lease, not CC.
			if seq > s.highest {
				s.highest = seq
				s.lastInbound.Store(time.Now().UnixNano())
			}
			if f.kind == frameDNSCapacity {
				// Advisory, authenticated, latest-only. Not reliable DATA and
				// no receipt is required: a newer report supersedes this one.
				s.acceptDNSCapacity(f, seq)
				continue
			}
			if f.kind == frameAccountPing || f.kind == frameAccountPong {
				if f.stream!=0 {s.handlePathProbe(f,seq)} else {s.handleAccountProbe(f, seq)}
				continue
			}
			if f.kind == frameReceipt {
				if f.stream != 0 || f.offset != 0 || len(f.data) == 0 || len(f.data) > 8*maxReceiptEntries || len(f.data)%8 != 0 {
					s.fail(ErrProtocol)
					return
				}
				s.publicationMu.Lock()
				var acknowledged []uint64
				var creditErr error
				s.mu.Lock()
                if rc35ServiceTailEnabled && s.delivery.rc35!=nil {
                    c:=s.delivery.rc35
                    now:=time.Now()
                    if rc35DiscoverySimplexEnabled {
                        if l,ok:=s.link.(*IMAPLink);ok {
                            if inbound:=l.lastInboundBulk.Load();inbound>0 {c.reverseBulkAt=time.Unix(0,inbound)}
                        }
                    }
                    if c.provider.at.IsZero()||now.Sub(c.provider.at)>=250*time.Millisecond {
                        if l,ok:=s.link.(*IMAPLink);ok {c.provider=l.rc35ProviderSample(s.cipher.id,now)}
                    }
                }
				for at := 0; at < len(f.data); at += 8 {
					id := binary.BigEndian.Uint64(f.data[at:])
					acknowledged = append(acknowledged, id)
					p := s.pending[id]
					if p == nil {
						continue
					}
					if p.kind == frameData && p.attempts > 0 {
						sample := time.Duration(0)
						if p.attempts == 1 {
							sample = time.Since(p.sent)
						}
						s.delivery.deliveredReceipt(len(p.wire), sample, time.Now(), !p.priority, p.deliveryMark, fromDNS, p.dnsFirst)
					}
					if p.attempts == 1 && !p.sent.IsZero() {
						sample := time.Since(p.sent)
						if p.kind == framePing || p.kind == framePong {
							s.delivery.observeReceiptControl(sample, time.Now(), fromDNS, p.dnsFirst)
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
					if p.dnsFirst {s.feedbackMailAvoided.Add(1);s.cancelDNSFeedback(id)}
					if p.kind == frameReset {
						creditErr = errors.Join(creditErr, s.releaseTerminalLocked(p.stream))
					}
					s.removePendingLocked(id, p, true)
				}
				s.notifyLocked()
				s.mu.Unlock()
				if creditErr != nil {
					s.publicationMu.Unlock()
					s.fail(creditErr)
					return
				}
				if batchStorage, ok := s.link.(interface {
					AcknowledgeBatch(SessionID, []uint64) error
				}); ok {
					if err := batchStorage.AcknowledgeBatch(s.cipher.id, acknowledged); err != nil {
						s.publicationMu.Unlock()
						s.fail(err)
						return
					}
				} else if storage, ok := s.link.(StorageLink); ok {
					for _, id := range acknowledged {
						if err := storage.Acknowledge(s.cipher.id, id); err != nil {
							s.publicationMu.Unlock()
							s.fail(err)
							return
						}
					}
				}
				s.publicationMu.Unlock()
				if fromDNS && !s.feedbackParallel.Load() {s.queueDNSReceiptConfirmation(seq)}
				continue
			}
			// ACK traffic has its own nonces and can overtake an old DATA
			// packet by more than a cache's width. Eviction must not discard
			// legitimate outstanding DATA. Stream operations are idempotent
			// after this bounded duplicate cache rolls.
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
			if f.kind == frameData && len(f.data) <= 4096 && !fromDNS && !acknowledged.needed(seq, duplicate, time.Now()) {
				continue
			}
			// A 5 Mbps burst across four streams can arrive in 3125-byte
			// chunks. Observe it without changing the bulk receipt threshold.
			if f.kind == frameData && !fromDNS && !duplicate && len(f.data) >= 1024 {
				s.duplexInput.Store(time.Now().UnixNano())
			}
			bulkReceipt := f.kind == frameData && len(f.data) > 4096
			if bulkReceipt && !fromDNS {
				if carrier, ok := s.link.(*IMAPLink); ok { carrier.lastInboundBulk.Store(time.Now().UnixNano()) }
			}
			select {
			case s.receipts <- receiptRequest{sequence: seq, bulk: bulkReceipt, background: rc35BackgroundReceipt(f.kind)}:
			case <-s.ctx.Done():
				return
			}
		}
	}
}

func (s *Session) apply(f frame) error {
	if f.kind == frameCapacityReport {
		return s.applyCapacityReport(f)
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
		if f.stream != 0 || len(f.data) != 0 {
			return ErrProtocol
		}
		if f.kind == framePing {
			return s.trySend(frame{kind: framePong, offset: f.offset}, true)
		}
		s.mu.Lock()
		if pong := s.pings[f.offset]; pong != nil {
			close(pong)
			delete(s.pings, f.offset)
		}
		s.mu.Unlock()
		return nil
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
		if !s.startupVerified && s.server {
			if carrier, ok := s.link.(*IMAPLink); ok && carrier.adaptiveAccounts.Load() && carrier.verifiedReadyCount(s.cipher.id) < 2 {
				return ErrCapacity
			}
			s.startupVerified = true
		}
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
		stream.mailProbe = string(f.data)==mailLatencyProbeTarget
		stream.internal = internalTarget(string(f.data))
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
	conn, err := s.dial(ctx, "tcp", target)
	dialCompleted := dialTimeout.Stop()
	if err != nil || !dialCompleted {
		if conn != nil {
			conn.Close()
		}
		stream.Close()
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
		s.mu.Lock()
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
	stream.mailProbe = target==mailLatencyProbeTarget
	stream.internal = internalTarget(target)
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
	done := make(chan struct{})
	s.pings[id] = done
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pings, id); s.mu.Unlock() }()
	if err := s.send(ctx, frame{kind: framePing, offset: id}, true); err != nil {
		return 0, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.ctx.Done():
		return 0, ErrClosed
	case <-done:
		return time.Since(start), nil
	}
}

type Snapshot struct {
 RC35ProviderTailReceipts uint64 `json:"rc35_provider_tail_receipts,omitempty"`
 RC35ProviderTaggedMS int64 `json:"rc35_provider_tagged_ms,omitempty"`
 RC35ProviderCommandMS int64 `json:"rc35_provider_command_ms,omitempty"`
 RC35ProviderAccounts int `json:"rc35_provider_accounts,omitempty"`
 RC35PaceRaises uint64 `json:"rc35_pace_raises,omitempty"`
 RC35StartupHints uint64 `json:"rc35_startup_hints,omitempty"`
 RC35DiscoveryFastSteps uint64 `json:"rc35_discovery_fast_steps,omitempty"`
 RC35DiscoveryDuplexBlocks uint64 `json:"rc35_discovery_duplex_blocks,omitempty"`
 RC35FastStartupHints uint64 `json:"rc35_fast_startup_hints,omitempty"`
	DNSFeedback DNSFeedbackStats `json:"dns_feedback"`
	BulkDeliveredBytes            uint64 `json:"bulk_delivered_bytes"`
	InteractiveSampleAtMS         int64  `json:"interactive_sample_at_ms,omitempty"`
	BulkPacingRateBPS             int64  `json:"bulk_pacing_bytes_per_second"`
	ReceiptRecoveryProbes         uint64 `json:"receipt_recovery_probes"`
	BulkPacingDeferrals           uint64 `json:"bulk_pacing_deferrals"`
	InteractiveReceiptRTTMS       int64  `json:"interactive_receipt_rtt_ms"`
	InteractiveReceiptMinRTTMS    int64  `json:"interactive_receipt_min_rtt_ms"`
	InteractiveQueueLimited       bool   `json:"interactive_queue_limited"`
	RelativeQueueGuardActive      bool   `json:"relative_queue_guard_active"`
	RelativeQueueGuardRecoveries  uint64 `json:"relative_queue_guard_recoveries"`
	HomePacingCeilingBPS          int64  `json:"home_pacing_ceiling_bytes_per_second,omitempty"`
	HomePacingProbeRaises         uint64 `json:"home_pacing_probe_raises"`
	HomePacingProbeCuts           uint64 `json:"home_pacing_probe_cuts"`
	WarmRestarts                  uint64 `json:"warm_restarts"`
	WarmRestartsAccepted          uint64 `json:"warm_restarts_accepted"`
	RelativeQueueEvidenceAtMS     int64  `json:"relative_queue_evidence_at_ms,omitempty"`
	RelativeQueueGuardUntilMS     int64  `json:"relative_queue_guard_until_ms,omitempty"`
	RelativeQueueGuardActivations uint64 `json:"relative_queue_guard_activations"`
	BulkDeliveryEpochResets       uint64 `json:"bulk_delivery_epoch_resets"`
	IdleControlTails              uint64 `json:"idle_control_tails"`
	BulkSaturatedMinRTTMS         int64  `json:"bulk_saturated_round_rtt_ms"`
	BulkDeliveryHorizonMS         int64  `json:"bulk_delivery_horizon_ms"`
	BulkSmoothedRTTMS             int64  `json:"bulk_receipt_rtt_ms"`
	BulkReceiptRTTMS              int64  `json:"bulk_receipt_min_rtt_ms"`
	BulkDeliveryRateBPS           int64  `json:"bulk_delivery_bytes_per_second"`
	BulkWindowLimited             bool   `json:"bulk_window_limited"`
	OpenRefusals                  uint64 `json:"open_refusals"`
	OpenWaits                     uint64 `json:"open_capacity_waits"`
	Streams                       int    `json:"streams"`
	PendingPackets                int    `json:"pending_packets"`
	PendingBytes                  int    `json:"pending_bytes"`
	DeliveryRTTMS                 int64  `json:"delivery_rtt_ms"`
	Closed                        bool   `json:"closed"`
	Failure                       string `json:"failure,omitempty"`
	ReceiptBackpressure           uint64 `json:"receipt_backpressure"`
	Retransmissions               uint64 `json:"retransmissions"`
	BulkOutstanding               uint64 `json:"bulk_outstanding_bytes"`
	ReceiveBuffered               int64  `json:"receive_buffered_bytes"`
	DeliveryFlight                int    `json:"delivery_flight_bytes"`
	DeliveryWindow                int    `json:"delivery_window_bytes"`
}

func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := Snapshot{DNSFeedback:s.DNSFeedbackStats(),BulkDeliveredBytes: s.delivery.totalDelivered, InteractiveSampleAtMS: s.delivery.controlAt.UnixMilli(), BulkPacingRateBPS: int64(s.delivery.pacingRate(time.Now())), BulkPacingDeferrals: s.delivery.pacer.deferrals, InteractiveReceiptRTTMS: s.delivery.controlRTT.Milliseconds(), InteractiveReceiptMinRTTMS: s.delivery.controlBase.Milliseconds(), InteractiveQueueLimited: time.Now().Before(s.delivery.controlSlowUntil), BulkSaturatedMinRTTMS: s.delivery.saturatedBase.Milliseconds(), BulkDeliveryHorizonMS: s.delivery.horizon.Milliseconds(), BulkSmoothedRTTMS: s.delivery.bulkRTT.Milliseconds(), BulkReceiptRTTMS: s.delivery.base.Milliseconds(), BulkDeliveryRateBPS: int64(s.delivery.rate), BulkWindowLimited: s.delivery.limited && s.delivery.flight+maxPayload > s.delivery.allowanceAt(time.Now()), OpenRefusals: s.openRefusals.Load(), OpenWaits: s.openWaits.Load(), Streams: len(s.streams), PendingPackets: len(s.pending), PendingBytes: s.pendingBytes,
		DeliveryRTTMS: s.rtt.Milliseconds(), Closed: s.err != nil, BulkOutstanding: s.bulkOutstanding,
		ReceiveBuffered: s.receiveBuffered.Load(), ReceiptBackpressure: s.receiptRetries.Load(), Retransmissions: s.retransmissions,
		DeliveryFlight: s.delivery.flight, DeliveryWindow: s.publicationLimit(time.Now())}
	now := time.Now()
	if c:=s.delivery.rc35;c!=nil {
  snapshot.RC35ProviderTailReceipts=c.providerTailReceipts
  snapshot.RC35ProviderTaggedMS=c.provider.tagged.Milliseconds()
  snapshot.RC35ProviderCommandMS=c.provider.command.Milliseconds()
  snapshot.RC35ProviderAccounts=c.provider.accounts
  snapshot.RC35PaceRaises=c.raises
  snapshot.RC35StartupHints=c.startupHints
  snapshot.RC35DiscoveryFastSteps=c.discoveryFastSteps
  snapshot.RC35DiscoveryDuplexBlocks=c.discoveryDuplexBlocks
  snapshot.RC35FastStartupHints=c.fastStartupHints
 }
 snapshot.ReceiptRecoveryProbes = s.delivery.receiptRecoveryProbes
 snapshot.RelativeQueueGuardActive = now.Before(s.delivery.queueGuardUntil)
	if !s.delivery.queueEvidenceAt.IsZero() {
		snapshot.RelativeQueueEvidenceAtMS = s.delivery.queueEvidenceAt.UnixMilli()
	}
	if !s.delivery.queueGuardUntil.IsZero() {
		snapshot.RelativeQueueGuardUntilMS = s.delivery.queueGuardUntil.UnixMilli()
	}
	snapshot.RelativeQueueGuardActivations = s.delivery.relativeGuardActivations
	snapshot.RelativeQueueGuardRecoveries = s.delivery.queueGuardRecoveries
	if s.delivery.homeBudgetActive() {
		snapshot.HomePacingCeilingBPS = int64(s.delivery.homeRateCeiling())
	}
	snapshot.HomePacingProbeRaises = s.delivery.homeProbe.raises
	snapshot.HomePacingProbeCuts = s.delivery.homeProbe.cuts
	snapshot.WarmRestarts = s.delivery.warmRestarts
	snapshot.WarmRestartsAccepted = s.delivery.warmAccepted
	snapshot.BulkDeliveryEpochResets = s.delivery.bulkEpochResets
	snapshot.IdleControlTails = s.delivery.idleControlTails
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

// TargetActiveAccounts reports the requested mobile active count within the committed grant.
func (s *Session) TargetActiveAccounts(granted int) int {
	n := int(s.activeLimit.Load())
	if n <= 0 {
		return granted
	}
	return min(n, granted)
}
