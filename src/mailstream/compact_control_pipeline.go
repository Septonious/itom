package mailstream

import (
	"context"
	"errors"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"itom.local/mailstream/v160"
)

// Only the session owner manages depth. Other users of writerBusy (including
// rotation and migration scheduling) still see a busy writer until both jobs
// have completed. A probe may share a small CONTROL publication, never DATA.
// Only independent small CONTROL commands can use this policy during bulk.
// Speculative DATA copies and application second tags remain quiet-only.
func (s *compactSessionIO) controlPipelinePolicy() bool {
	return s.tuning.controlPipeline && s.tuning.reference == nil && (s.fastPolicy(true) || s.tuning.loadedControlPipeline && s.desktopControlPath)
}

func (s *compactSessionIO) receiptPipelinePolicy() bool {
	return s.tuning.receiptPipeline && s.controlPipelinePolicy()
}

func (s *compactSessionIO) pipelineEligible(lane int, body []byte) bool {
	if !s.controlPipelinePolicy() || lane%2 != 0 || s.tuning.reference != nil || lane < 0 || lane >= len(s.lanes) {
		return false
	}
	l := &s.lanes[lane]
	return l.transition == nil && l.writer.currentPipe().client.Caps().Has(imap.CapLiteralMinus) && len(encodeMail(body)) <= 4096
}
func (s *compactSessionIO) canShareControl(lane int) bool {
	return s.controlPipelinePolicy() && lane >= 0 && lane < len(s.lanes) && lane%2 == 0 && s.pipelineDepth[lane] == 1 && (s.writerBusy[lane] == compactWriterApplication || s.writerBusy[lane] == compactWriterHedge || s.receiptPipelinePolicy() && s.writerBusy[lane] == compactWriterReceipt) && s.lanes[lane].transition == nil
}
func (s *compactSessionIO) claimPublicationWriter(lane int, work compactWriterWork, pipeline bool) {
	if pipeline {
		if s.pipelineDepth == nil {
			s.pipelineDepth = make(map[int]int)
		}
		s.pipelineDepth[lane]++
	}
	if s.writerBusy[lane] == compactWriterIdle {
		s.writerBusy[lane] = work
	}
}
func (s *compactSessionIO) releasePublicationWriter(lane int, pipeline bool) {
	if pipeline {
		s.pipelineDepth[lane]--
		if s.pipelineDepth[lane] > 0 {
			return
		}
		delete(s.pipelineDepth, lane)
	}
	delete(s.writerBusy, lane)
}

type compactPipelineRequest struct {
	ctx         context.Context
	fl          v160.FolderLease
	body        []byte
	recovery    bool
	cfg         *MailAccount
	class       string
	first, last uint64
	timing      *compactAppendTiming
	res         []v160.Reservation
	err         error
	done        chan struct{}
}
type compactAppendGroup struct {
	queue    chan *compactPipelineRequest
	accepted int // protected by pipelineMu
}
type compactTagResult struct {
	q    *compactPipelineRequest
	data *imap.AppendData
	err  error
}

// A group accepts at most two small non-synchronizing literals. The command
// emitter is serial, while tagged replies may be independently outstanding.
// The mailbox mutex remains held across BOTH tags, preserving producer fences.
func (m *compactMailbox) publishPipelinedCarrier(ctx context.Context, fl v160.FolderLease, body []byte, recovery bool, cfg *MailAccount, class string, first, last uint64, timing *compactAppendTiming) ([]v160.Reservation, error) {
	q := &compactPipelineRequest{ctx: ctx, fl: fl, body: body, recovery: recovery, cfg: cfg, class: class, first: first, last: last, timing: timing, done: make(chan struct{})}
	m.pipelineMu.Lock()
	g := m.pipeline
	if g == nil || g.accepted >= 2 {
		g = &compactAppendGroup{queue: make(chan *compactPipelineRequest, 2)}
		m.pipeline = g
		go m.runAppendGroup(g)
	}
	g.accepted++
	g.queue <- q
	m.pipelineMu.Unlock()
	<-q.done
	return q.res, q.err
}
func (m *compactMailbox) runAppendGroup(g *compactAppendGroup) {
	m.pipelineSerial.Lock()
	defer m.pipelineSerial.Unlock()
	first := <-g.queue
	m.mu.Lock()
	pipe := m.pipe
	tags := make(chan compactTagResult, 2)
	jobs := []*compactPipelineRequest{first}
	inflight := 0
	failed := false
	stop, err := m.limit(first.ctx)
	start := func(q *compactPipelineRequest) {
		if failed {
			q.err = ErrClosed
			return
		}
		if err != nil {
			q.err = err
			failed = true
			return
		}
		if q.ctx.Err() != nil {
			q.err = q.ctx.Err()
			return
		}
		if q.fl != first.fl || m.check(q.fl) != nil {
			q.err = v160.ErrConflict
			failed = true
			return
		}
		encoded := encodeMail(q.body)
		if len(encoded) > 4096 || !pipe.client.Caps().Has(imap.CapLiteralMinus) {
			q.err = v160.ErrCapacity
			return
		}
		q.timing.pipe, q.timing.phase = pipe.traceID, "reserve"
		t := time.Now()
		q.res, q.err = m.registry.Reserve(q.fl, []int{len(encoded)}, q.recovery)
		m.trace.reserve.observe(time.Since(t), len(encoded), 1, q.err != nil)
		if q.err != nil {
			return
		}
		q.timing.reservation = q.res[0].ID
		name, _ := q.fl.Folder.Name()
		q.timing.phase = "append_literal"
		q.timing.literalStart = time.Now()
		cmd, e := pipe.startAppend(name, encoded)
		q.timing.literalEnd = time.Now()
		m.trace.literal.observe(q.timing.literalEnd.Sub(q.timing.literalStart), len(encoded), 1, e != nil)
		if e != nil {
			q.err = errors.Join(e, m.registry.UnknownAppend(q.res[0]))
			failed = true
			pipe.close()
			return
		}
		q.timing.phase = "append_tag"
		inflight++
		go func(cmd *imapclient.AppendCommand) { data, e := cmd.Wait(); tags <- compactTagResult{q, data, e} }(cmd)
	}
	start(first)
	finish := func(r compactTagResult) {
		inflight--
		q := r.q
		q.timing.tagEnd = time.Now()
		q.timing.tagOK = r.err == nil && r.data != nil
		m.trace.appendTag.observe(q.timing.tagEnd.Sub(q.timing.literalEnd), len(q.body), 1, !q.timing.tagOK)
		q.err = r.err
		if q.err == nil && r.data != nil {
			q.timing.phase = "ledger_confirm"
			t := time.Now()
			q.err = m.registry.ConfirmAppend(q.res[0], r.data.UIDValidity, uint32(r.data.UID))
			m.trace.confirm.observe(time.Since(t), len(q.body), 1, q.err != nil)
		} else if q.err == nil {
			q.err = v160.ErrConflict
		}
		if q.err != nil {
			q.err = errors.Join(q.err, m.registry.UnknownAppend(q.res[0]))
			failed = true
			pipe.close()
		}
	}
	for {
		if inflight == 0 {
			// Close admission atomically with observing the empty queue. A concurrent
			// caller either belongs to this group or to a later fully fenced group.
			m.pipelineMu.Lock()
			select {
			case q := <-g.queue:
				m.pipelineMu.Unlock()
				jobs = append(jobs, q)
				start(q)
				continue
			default:
			}
			if m.pipeline == g {
				m.pipeline = nil
			}
			m.pipelineMu.Unlock()
			break
		}
		select {
		case q := <-g.queue:
			jobs = append(jobs, q)
			start(q)
		case r := <-tags:
			finish(r)
		}
	}
	if stop != nil {
		stop()
	}
	m.mu.Unlock()
	// Preserve the established single-lost-tag recovery path. Multiple uncertain
	// tags are never resent. Only an exact complete inventory can settle
	// the entire uncertain suffix; otherwise retain charges and fail closed.
	if len(jobs) == 1 {
		q := jobs[0]
		q.res, q.err = m.recoverCarrierAppend(q.ctx, q.fl, q.body, q.recovery, q.cfg, q.class, q.first, q.last, q.timing, pipe, q.res, q.err)
	} else if failed && !m.recoverAppendGroup(pipe, jobs) {
		for _, q := range jobs {
			if q.err != nil && !errors.Is(q.err, v160.ErrCapacity) {
				f := newCompactWriteFailure(q.fl, q.class, q.first, q.last, len(q.body), *q.timing, pipe, len(q.res), q.err)
				f.Outcome = "pipeline_fenced"
				m.trace.recordWriteFailure(f)
			}
		}
	}
	for _, q := range jobs {
		close(q.done)
	}
}

// A second application tag is a last-resort admission, after the owner has
// given ready pinned replies and independent idle writers their opportunity.
func (l *compactApplicationLink) chooseSharedResponse(ctx context.Context, body []byte) (int, error) {
	for i := 0; i < l.io.responsePartition(); i += 2 {
		lane := &l.io.lanes[i]
		if lane.standby || l.io.writerBusy[i] != compactWriterApplication || lane.publicationClass != compactEstablishedClass || !l.io.canShareControl(i) || !l.io.pipelineEligible(i, body) {
			continue
		}
		protected := false
		if l.probes != nil {
			for _, q := range l.probes.replies {
				if q.lane == i {
					protected = true
				}
			}
			for _, q := range l.probes.deferred {
				if q.account == lane.writer.id {
					protected = true
				}
			}
			for _, q := range l.probes.waiting {
				if q.lane == i {
					protected = true
				}
			}
		}
		if protected {
			continue
		}
		if e := l.io.writable(ctx, i, false, true); e == nil {
			return i, nil
		} else if !errors.Is(e, v160.ErrCapacity) {
			return 0, e
		}
	}
	return 0, v160.ErrCapacity
}
