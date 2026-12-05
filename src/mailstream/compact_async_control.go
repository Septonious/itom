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
}

func newCompactAsyncControl(ctx context.Context, io *compactSessionIO, wake chan struct{}) *compactAsyncControl {
	ctx, cancel := context.WithCancel(ctx)
	if io.writerBusy == nil {
		io.writerBusy = make(map[int]compactWriterWork)
	}
	return &compactAsyncControl{ctx: ctx, cancel: cancel, io: io, wake: wake, ready: make(chan compactControlResult, cap(io.lanes)/2)}
}
func (c *compactAsyncControl) submit(ctx context.Context, lane int, wire []byte, recovery bool, complete func(error) error, probes ...*compactProbePublication) error {
	return c.submitClass(ctx, lane, wire, recovery, compactWriterFeedback, complete, probes...)
}
func (c *compactAsyncControl) submitClass(ctx context.Context, lane int, wire []byte, recovery bool, work compactWriterWork, complete func(error) error, probes ...*compactProbePublication) error {
	if lane < 0 || lane >= len(c.io.lanes) || lane%2 != 0 {
		return v160.ErrProtocol
	}
	if c.io.writerBusy[lane] != compactWriterIdle {
		return v160.ErrCapacity
	}
	if err := c.io.writable(ctx, lane, recovery); err != nil {
		return err
	}
	body, err := v160.Pack([][]byte{wire})
	if err != nil {
		return err
	}
	l := &c.io.lanes[lane]
	writer, lease := l.writer, l.out
	c.io.writerBusy[lane] = work
	if len(probes) == 1 && probes[0] != nil {
		c.io.writerBusy[lane] = compactWriterProbe
	}
	var cfg *MailAccount
	if roster := c.io.roster; roster != nil {
		if account, ok := roster.configs[writer.id]; ok {
			cfg = &account
		}
	}
	class := string(c.io.writerBusy[lane])
	record := binary.BigEndian.Uint64(wire[:8])
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		start := time.Now()
		var timing compactAppendTiming
		res, e := writer.publishCarrier(c.ctx, lease, body, recovery, cfg, class, record, record, &timing)
		var probe *compactProbePublication
		if len(probes) == 1 && probes[0] != nil {
			p := *probes[0]
			p.started, p.timing = start, timing
			probe = &p
		}
		l.trace.publish.observe(time.Since(start), len(body), 1, e != nil)
		c.ready <- compactControlResult{lane: lane, reserved: res, err: e, complete: complete, probe: probe}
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
			delete(c.io.writerBusy, r.lane)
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
func (s *compactSessionIO) flushAsync(ctx context.Context) error {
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
	lane, err := s.choose(ctx, 0, true)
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
	err = c.submit(ctx, lane, wire, true, func(e error) error {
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
