package mailstream

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"time"
)

const (
	feedbackLanes      = 4
	interactiveLanes   = 3
	bulkLanes          = 2
	auxiliaryLaneCount = feedbackLanes + interactiveLanes + bulkLanes
)

type auxiliaryLane struct {
	conn  net.Conn
	class AuxiliaryClass
}

// PacketLanes is a bounded physical publication service. All lanes share the
// same Rev4 client engine; they do not have their own packet credits. Losing a
// lane never terminates the standing logical ITOM session.
type PacketLanes struct {
	ctx                                                               context.Context
	cancel                                                            context.CancelFunc
	mu                                                                sync.Mutex
	wg                                                                sync.WaitGroup
	closed                                                            bool
	lanes                                                             [auxiliaryLaneCount]*auxiliaryLane
	queues                                                            [3]chan []byte
	incoming                                                          chan []byte
	status                                                            AuxiliaryStatus
	budget                                                            auxiliaryBudget
	dataPending                                                       int
	feedbackWaiting                                                   int
	feedbackOffered, feedbackScheduled, dataScheduled, budgetRefusals uint64
	// Authority lanes accept feedback before a fresh peer capacity observation.
	// Application data requires a report belonging to the current session.
	requirePeerCapacity bool
	peerSession         SessionID
	peerSequence        uint64
	peerSeen            bool
	peerAt              time.Time
	// If false, DNS-only callers may still use the bulk lane. Hybrid admission
	// requires sufficient spare capacity before accepting interactive DATA.
	hybrid bool
}

func NewPacketLanes(parent context.Context, hybrid bool) *PacketLanes {
	ctx, cancel := context.WithCancel(parent)
	p := &PacketLanes{ctx: ctx, cancel: cancel, incoming: make(chan []byte, 256), hybrid: hybrid, status: AuxiliaryStatus{Configured: true, State: "connecting"}}
	p.queues[AuxiliaryFeedback] = make(chan []byte, 128)
	p.queues[AuxiliaryInteractive] = make(chan []byte, 16)
	p.queues[AuxiliaryBulk] = make(chan []byte, 8)
	return p
}
func laneClass(n int) AuxiliaryClass {
	if n < feedbackLanes {
		return AuxiliaryFeedback
	}
	if n < feedbackLanes+interactiveLanes {
		return AuxiliaryInteractive
	}
	return AuxiliaryBulk
}
func (p *PacketLanes) Receive() <-chan []byte { return p.incoming }
func (p *PacketLanes) Status() AuxiliaryStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.refreshBudgetLocked(now)
	s := p.status
	s.FeedbackLanesOpen = p.laneCount(AuxiliaryFeedback)
	s.InteractiveLanesOpen = p.laneCount(AuxiliaryInteractive)
	s.BulkLanesOpen = p.laneCount(AuxiliaryBulk)
	s.CapacityBPS = p.budget.capacity
	s.FeedbackNowBPS, s.FeedbackMeanBPS = p.budget.feedbackNow, p.budget.feedbackMean
	s.TotalLimitBPS, s.FeedbackReserveBPS, s.DataLimitBPS = p.budget.totalRate, p.budget.reserve, p.budget.dataRate
	s.FeedbackOfferedBytes, s.FeedbackScheduledBytes, s.DataScheduledBytes, s.DataBudgetRefusals = p.feedbackOffered, p.feedbackScheduled, p.dataScheduled, p.budgetRefusals
	s.FeedbackQueued = len(p.queues[AuxiliaryFeedback])
	s.DataQueued = len(p.queues[AuxiliaryInteractive]) + len(p.queues[AuxiliaryBulk])
	if p.closed {
		s.State = "off"
	} else if p.requirePeerCapacity && p.budget.capacity == 0 && s.State == "ready" {
		s.State = "degraded"
	}
	return s
}
func (p *PacketLanes) SetStatus(s AuxiliaryStatus) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s.Configured = true
	p.status = s
	p.refreshBudgetLocked(time.Now())
}

func (p *PacketLanes) availableCapacityLocked(now time.Time) int64 {
	if p.closed || p.ctx.Err() != nil || p.status.State != "ready" && p.status.State != "degraded" {
		return 0
	}
	if p.requirePeerCapacity && (!p.peerSeen || now.Sub(p.peerAt) > peerDNSCapacityTTL) {
		return 0
	}
	return p.status.CapacityBPS
}
func (p *PacketLanes) refreshBudgetLocked(now time.Time) {
	capacity := p.availableCapacityLocked(now)
	var bootstrap int64
	if p.requirePeerCapacity && capacity == 0 && !p.closed && p.ctx.Err() == nil &&
		(p.status.State == "ready" || p.status.State == "degraded") {
		if !p.peerSeen {
			bootstrap = auxBootstrapCeilingBPS
		} else if now.Sub(p.peerAt) > peerDNSCapacityTTL {
			// An expired positive observation permits only bounded recovery
			// control, never more than its last known aggregate ceiling.
			bootstrap = min(auxBootstrapCeilingBPS, p.status.CapacityBPS*3/4)
		}
	}
	p.budget.refreshWithBootstrap(now, capacity, bootstrap)
}
func (p *PacketLanes) laneCount(class AuxiliaryClass) int {
	n := 0
	for _, l := range p.lanes {
		if l != nil && l.class == class {
			n++
		}
	}
	return n
}
func (p *PacketLanes) TrySend(ctx context.Context, wire []byte, class AuxiliaryClass) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if class > AuxiliaryBulk {
		return ErrProtocol
	}
	if _, _, _, err := parseHeader(wire); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.ctx.Err() != nil {
		return ErrClosed
	}
	if class == AuxiliaryFeedback && len(wire) > 1024 || class == AuxiliaryInteractive && len(wire) > 4096+128 {
		return ErrCapacity
	}
	now := time.Now()
	charge := recordCharge(wire)
	if class == AuxiliaryFeedback {
		p.feedbackOffered += uint64(charge)
		p.budget.recordFeedback(now, charge)
	}
	p.refreshBudgetLocked(now)
	if p.status.State != "ready" && p.status.State != "degraded" || p.laneCount(class) == 0 {
		return ErrCapacity
	}
	if class == AuxiliaryFeedback && p.budget.totalRate == 0 {
		return ErrCapacity
	}
	if class != AuxiliaryFeedback {
		// Hybrid fast DATA must be ready to leave promptly. It does not
		// acquire a long pacing debt: IMAP is available as immediate fallback.
		// DNS-only and mail-outage bulk may wait, but the writer still obeys
		// the same shared cap and yields to queued feedback.
		if p.budget.dataRate == 0 || class == AuxiliaryInteractive && p.hybrid &&
			(p.status.State != "ready" || len(p.queues[AuxiliaryFeedback]) > 0 || p.feedbackWaiting > 0 || float64(p.dataPending+charge) > p.budget.availableData()) {
			p.budgetRefusals++
			return ErrCapacity
		}
	}
	select {
	case p.queues[class] <- bytes.Clone(wire):
		if class != AuxiliaryFeedback {
			p.dataPending += charge
		}
		return nil
	default:
		return ErrCapacity
	}
}

// Bind replaces one physical lane. Record context is fresh on replacement.
// A failed write is not a logical acknowledgement; ITOM retains the packet
// for retry. A receipt lost with DNS is independently carried by IMAP.
func (p *PacketLanes) Bind(n int, conn net.Conn) error {
	if n < 0 || n >= len(p.lanes) || conn == nil {
		return ErrProtocol
	}
	p.mu.Lock()
	if p.closed || p.ctx.Err() != nil {
		p.mu.Unlock()
		return ErrClosed
	}
	old := p.lanes[n]
	l := &auxiliaryLane{conn: conn, class: laneClass(n)}
	p.lanes[n] = l
	p.wg.Add(1)
	p.mu.Unlock()
	if old != nil {
		_ = old.conn.Close()
	}
	go p.runLane(n, l)
	return nil
}
func (p *PacketLanes) runLane(n int, l *auxiliaryLane) {
	defer p.wg.Done()
	defer func() {
		p.mu.Lock()
		if p.lanes[n] == l {
			p.lanes[n] = nil
		}
		p.mu.Unlock()
	}()
	ctx, cancel := context.WithCancel(p.ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = l.conn.Close() })
	defer stop()
	defer l.conn.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		reader := auxiliaryRecordReader{r: bufio.NewReader(l.conn)}
		for {
			wire, e := reader.readRecord()
			if e != nil {
				return
			}
			select {
			case p.incoming <- wire:
			case <-ctx.Done():
				return
			}
		}
	}()
	writer := auxiliaryRecordWriter{}
	queue := p.queues[l.class]
	// Feedback has dedicated lane owners. Batch only packets already waiting;
	// never delay a fresh receipt merely to fill a DNS payload.
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case wire := <-queue:
			data, e := writer.appendRecord(nil, wire)
			if e != nil {
				if l.class != AuxiliaryFeedback {
					p.mu.Lock()
					p.dataPending -= recordCharge(wire)
					p.mu.Unlock()
				}
				cancel()
				break
			}
			for len(data) < 1024 && l.class == AuxiliaryFeedback {
				select {
				case next := <-queue:
					data, e = writer.appendRecord(data, next)
				default:
					goto publish
				}
				if e != nil {
					break
				}
			}
		publish:
			if e != nil {
				cancel()
				break
			}
			// Bound one physical write. Closing a lane cancels any in-flight call;
			// no replacement goroutine can keep its old compression state alive.
			if l.class == AuxiliaryFeedback {
				e = p.writeBudgeted(ctx, l.conn, data, true)
			} else {
				e = p.writeData(ctx, l.conn, data)
				p.mu.Lock()
				p.dataPending -= recordCharge(wire)
				p.mu.Unlock()
			}
			if e != nil {
				cancel()
			}
		}
	}
	cancel()
	_ = l.conn.Close()
	<-done
}
func writeRecordBytes(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n <= 0 || n > len(b) {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

func (p *PacketLanes) Disconnect() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.budget.tokens, p.budget.totalTokens = 0, 0
	for n, l := range p.lanes {
		if l != nil {
			_ = l.conn.Close()
			p.lanes[n] = nil
		}
	}
	for class, q := range p.queues {
	drain:
		for {
			select {
			case wire := <-q:
				if AuxiliaryClass(class) != AuxiliaryFeedback {
					p.dataPending -= recordCharge(wire)
				}
			default:
				break drain
			}
		}
	}
}
func (p *PacketLanes) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.cancel()
	p.mu.Unlock()
	p.Disconnect()
	p.wg.Wait()
	close(p.incoming)
	return nil
}
func (p *PacketLanes) HasLane(n int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return n >= 0 && n < len(p.lanes) && p.lanes[n] != nil
}

// writeData meters the actual framed bytes at publication, not just queue
// admission. Queued records cannot bypass a later capacity cut. The bounded
// chunk allows feedback to take priority between application writes. Tokens
// spent on a failed physical write are not refunded.
func (p *PacketLanes) writeData(ctx context.Context, conn net.Conn, data []byte) error {
	return p.writeBudgeted(ctx, conn, data, false)
}

// Both classes debit the aggregate bucket. Feedback also blocks DATA
// admission while waiting for credit, but not during an already scheduled
// physical write: the Rev4 scheduler owns priority for those exchanges.
func (p *PacketLanes) writeBudgeted(ctx context.Context, conn net.Conn, data []byte, feedback bool) error {
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	lastProgress := time.Now()
	waiting := false
	defer func() {
		if waiting {
			p.mu.Lock()
			p.feedbackWaiting--
			p.mu.Unlock()
		}
	}()
	for len(data) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.mu.Lock()
		p.refreshBudgetLocked(time.Now())
		n := 0
		if feedback {
			if !waiting {
				p.feedbackWaiting++
				waiting = true
			}
			minimum := min(len(data), 1024, int(p.budget.totalBurst()))
			if minimum > 0 && p.budget.totalTokens >= float64(minimum) {
				n = p.budget.takeFeedback(min(len(data), 16<<10))
				p.feedbackScheduled += uint64(n)
				p.feedbackWaiting--
				waiting = false
			}
		} else if len(p.queues[AuxiliaryFeedback]) == 0 && p.feedbackWaiting == 0 {
			minimum := min(len(data), 1024, int(p.budget.burst()))
			if minimum > 0 && p.budget.availableData() >= float64(minimum) {
				n = p.budget.take(min(len(data), 16<<10))
				p.dataScheduled += uint64(n)
			}
		}
		p.mu.Unlock()
		if n == 0 {
			// No fresh capacity or sustained priority demand must not pin a
			// lane forever. Session retains reliable packet ownership.
			if time.Since(lastProgress) >= 3*time.Second {
				return ErrCapacity
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if err := writeRecordBytes(conn, data[:n]); err != nil {
			return err
		}
		data = data[n:]
		lastProgress = time.Now()
	}
	return nil
}
