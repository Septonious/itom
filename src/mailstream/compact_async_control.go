package mailstream

import (
	"context"
	"encoding/binary"
	"errors"
	"itom.local/mailstream/v160"
	"sync"
	"time"
)

// The owner retains protocol state; workers execute only a prepared APPEND.
// Raw control and application publishers share physical writer busy bits.
type compactAsyncControl struct {
	ctx              context.Context
	cancel           context.CancelFunc
	io               *compactSessionIO
	wake             chan struct{}
	ready            chan compactControlResult
	wg               sync.WaitGroup
	feedbackInFlight int
	feedbackDue      time.Time
}
type compactControlResult struct {
	lane     int
	reserved []v160.Reservation
	err      error
	complete func(error) error
	probe    *compactProbePublication
	pipeline bool
}

func newCompactAsyncControl(ctx context.Context, io *compactSessionIO, wake chan struct{}) *compactAsyncControl {
	ctx, cancel := context.WithCancel(ctx)
	if io.writerBusy == nil {
		io.writerBusy = make(map[int]compactWriterWork)
	}
	return &compactAsyncControl{ctx: ctx, cancel: cancel, io: io, wake: wake, ready: make(chan compactControlResult, cap(io.lanes))}
}
func (c *compactAsyncControl) submit(ctx context.Context, lane int, wire []byte, recovery bool, complete func(error) error, probes ...*compactProbePublication) error {
	return c.submitClass(ctx, lane, wire, recovery, compactWriterFeedback, complete, probes...)
}
func (c *compactAsyncControl) submitClass(ctx context.Context, lane int, wire []byte, recovery bool, work compactWriterWork, complete func(error) error, probes ...*compactProbePublication) error {
	if lane < 0 || lane >= len(c.io.lanes) || (lane%2 != 0 && work != compactWriterHedge) {
		return v160.ErrProtocol
	}
	body, err := v160.Pack([][]byte{wire})
	if err != nil {
		return err
	}
	if len(probes) == 1 && probes[0] != nil {
		work = compactWriterProbe
	}
	// Pack already-ready idempotent receipts onto an existing CONTROL
	// publication. Never delay the response, duplicate custody, or exceed
	// the non-synchronizing literal bound. Urgent slot ACKs remain separate.
	var ids []uint64
	if c.io.fastPolicy(c.io.tuning.responseIsolation) && work == compactWriterProbe && len(c.io.acks) == 0 && len(c.io.receipts) != 0 {
		ids = make([]uint64, 0, min(256, len(c.io.receipts)))
		for seq := range c.io.receipts {
			ids = append(ids, seq)
			if len(ids) == cap(ids) {
				break
			}
		}
		feedback, _, e := c.io.channel.Feedback(ids)
		if e != nil {
			return e
		}
		if packed, e := v160.Pack([][]byte{wire, feedback}); e == nil && len(encodeMail(packed)) <= 4096 {
			body = packed
		} else {
			ids = nil
		}
	}
	// Only pinned probes may join a busy small application writer. Feedback
	// and rotation continue to use an exclusive writer.
	// Ordinary idempotent receipt inventories may also own the first
	// non-synchronizing tag. A pending probe can join them, but urgent slot
	// acknowledgements and maintenance remain exclusive.
	pipeline := (work == compactWriterProbe || work == compactWriterHedge || work == compactWriterReceipt && c.io.fastPolicy(c.io.tuning.receiptPipeline)) && c.io.pipelineEligible(lane, body)
	if err := c.io.writable(ctx, lane, recovery, pipeline && work == compactWriterProbe); err != nil {
		return err
	}
	l := &c.io.lanes[lane]
	writer, lease := l.writer, l.out
	c.io.claimPublicationWriter(lane, work, pipeline)
	if len(ids) > 0 {
		for _, seq := range ids {
			delete(c.io.receipts, seq)
		}
		c.feedbackDue = time.Time{}
		original := complete
		complete = func(e error) error {
			if e != nil {
				for _, seq := range ids {
					c.io.receipts[seq] = struct{}{}
				}
			}
			if original != nil {
				return original(e)
			}
			return nil
		}
	}
	var cfg *MailAccount
	if roster := c.io.roster; roster != nil {
		if account, ok := roster.configs[writer.id]; ok {
			cfg = &account
		}
	}
	class := string(work)
	record := binary.BigEndian.Uint64(wire[:8])
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		start := time.Now()
		var timing compactAppendTiming
		fn := writer.publishCarrier
		if pipeline {
			fn = writer.publishPipelinedCarrier
		}
		res, e := fn(c.ctx, lease, body, recovery, cfg, class, record, record, &timing)
		var probe *compactProbePublication
		if len(probes) == 1 && probes[0] != nil {
			p := *probes[0]
			p.started, p.timing = start, timing
			probe = &p
		}
		l.trace.publish.observe(time.Since(start), len(body), 1, e != nil)
		c.ready <- compactControlResult{lane: lane, reserved: res, err: e, complete: complete, probe: probe, pipeline: pipeline}
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}()
	return nil
}
func (c *compactAsyncControl) collect() (bool, error) {
	progress := false
	for {
		select {
		case r := <-c.ready:
			c.io.releasePublicationWriter(r.lane, r.pipeline)
			if p := r.probe; p != nil {
				c.io.traceAppendTiming(r.lane, p.token, p.record, p.kind, p.started, p.timing)
			}
			if r.err != nil && (len(r.reserved) != 0 || !errors.Is(r.err, v160.ErrCapacity)) {
				return progress, c.io.fail(r.err)
			}
			if r.complete != nil {
				if err := r.complete(r.err); err != nil {
					return progress, err
				}
			}
			progress = true
		default:
			return progress, nil
		}
	}
}
func (c *compactAsyncControl) stop() { c.cancel(); c.wg.Wait() }
func (s *compactSessionIO) flushAsync(ctx context.Context, protected ...map[int]bool) error {
	c := s.asyncControl
	// Detach a bounded number of receipt inventories on independent CONTROL
	// writers. Leave at least one lane outside the feedback limit when possible.
	// Receipt frames are idempotent, and only the owner changes these counters.
	limit := min(max(1, s.tuning.feedbackPaths), max(1, len(s.lanes)/2-1))
	if len(s.receipts) == 0 {
		c.feedbackDue = time.Time{}
	}
	if c.feedbackInFlight >= limit || (len(s.acks) == 0 && len(s.receipts) == 0) {
		return nil
	}
	if len(s.acks) == 0 && len(s.receipts) < 32 && s.tuning.feedbackCoalesce > 0 {
		now := time.Now()
		if c.feedbackDue.IsZero() {
			c.feedbackDue = now.Add(s.tuning.feedbackCoalesce)
		}
		if now.Before(c.feedbackDue) {
			return nil
		}
	}
	lane, err := s.chooseReceiptWriter(ctx, protected...)

	if err != nil {
		return err
	}
	if len(s.acks) > 0 {
		wire := s.acks[0]
		err = c.submit(ctx, lane, wire, true, func(e error) error {
			c.feedbackInFlight--
			if e != nil {
				s.acks = append([][]byte{wire}, s.acks...)
			}
			return nil
		})
		if err == nil {
			c.feedbackInFlight++
			s.acks[0] = nil
			s.acks = s.acks[1:]
		}
		return err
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
	work := compactWriterFeedback
	if s.fastPolicy(s.tuning.receiptPipeline) {
		work = compactWriterReceipt
	}
	err = c.submitClass(ctx, lane, wire, true, work, func(e error) error {
		c.feedbackInFlight--
		if e != nil {
			for _, seq := range ids {
				s.receipts[seq] = struct{}{}
			}
		}
		return nil
	})
	if err == nil {
		c.feedbackInFlight++
		c.feedbackDue = time.Time{}
		for _, seq := range ids {
			delete(s.receipts, seq)
		}
	}
	return err
}

// Prefer independent accounts for idempotent receipt inventories while pinned
// exchanges remain outstanding. This is a soft reservation: custody and
// ordinary feedback always retain the original fallback for forward progress.
func (s *compactSessionIO) chooseReceiptWriter(ctx context.Context, protected ...map[int]bool) (int, error) {
	partition := map[int]bool(nil)
	if s.fastPolicy(s.tuning.priorityReceiptIsolation) && len(s.acks) == 0 && len(s.lanes) >= 12 {
		partition = make(map[int]bool)
		for i := 0; i < s.responsePartition(); i += 2 {
			partition[i] = true
		}
	}
	if s.fastPolicy(s.tuning.reserveReceiptAccounts) && len(s.acks) == 0 && len(protected) == 1 && len(protected[0]) > 0 {
		avoid := make(map[int]bool, len(partition)+len(protected[0]))
		for i := range partition {
			avoid[i] = true
		}
		for i, reserved := range protected[0] {
			if reserved {
				avoid[i] = true
			}
		}
		lane, err := s.chooseExcept(ctx, 0, true, avoid)
		if !errors.Is(err, v160.ErrCapacity) {
			return lane, err
		}
		// Use a spare response writer before contending with a pinned exchange.
		lane, err = s.chooseExcept(ctx, 0, true, protected[0])
		if !errors.Is(err, v160.ErrCapacity) {
			return lane, err
		}
	}
	if len(partition) > 0 {
		lane, err := s.chooseExcept(ctx, 0, true, partition)
		if !errors.Is(err, v160.ErrCapacity) {
			return lane, err
		}
	}
	return s.choose(ctx, 0, true)
}
