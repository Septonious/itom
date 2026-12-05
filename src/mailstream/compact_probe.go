package mailstream

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"itom.local/mailstream/v160"
)

// Probe operations are pinned to an actual CONTROL account, not inferred from
// ordinary delivery receipts. The carrier owner alone mutates the pending
// maps. A bounded deadline abandons an obsolete encrypted record without
// refunding its durable mailbox charge.
type compactProbeRequest struct {
	ctx        context.Context
	account    string
	token      uint64
	start      time.Time
	expires    time.Time
	done       chan error
	lane       int
	waitReason string
}
type compactProbeReply struct {
	lane       int
	token      uint64
	expires    time.Time
	waitReason string
}
type compactProbes struct {
	seq          atomic.Uint64
	requests     chan *compactProbeRequest
	waiting      map[uint64]*compactProbeRequest
	publications map[uint64]time.Time
	replies      []compactProbeReply
	deferred     []*compactProbeRequest
}

func newCompactProbes() *compactProbes {
	return &compactProbes{requests: make(chan *compactProbeRequest, 32), waiting: make(map[uint64]*compactProbeRequest), publications: make(map[uint64]time.Time)}
}
func (l *compactApplicationLink) pingAccount(ctx, life context.Context, account string) (time.Duration, error) {
	if !validIdentity(account) {
		return 0, ErrProtocol
	}
	q := &compactProbeRequest{ctx: ctx, account: account, token: l.probes.seq.Add(1), start: time.Now(), done: make(chan error, 1), lane: -1}
	if q.token == 0 {
		return 0, ErrCapacity
	}
	select {
	case l.probes.requests <- q:
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-life.Done():
		return 0, ErrClosed
	default:
		return 0, ErrCapacity
	}
	select {
	case l.wake <- struct{}{}:
	default:
	}
	select {
	case err := <-q.done:
		if err != nil {
			return 0, err
		}
		return time.Since(q.start), nil
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-life.Done():
		return 0, ErrClosed
	}
}
func (p *compactProbes) receive(io *compactSessionIO, lane int, f v160.Frame) error {
	io.traceProbe(lane, f.Offset, 0, compactProbeKind(f.Kind), "authenticated_receive", time.Now(), 0)
	if f.Kind == v160.AccountPing {
		io.traceEvent(lane, f.Offset, "probe_ping_received", time.Now(), 0)
		if len(p.replies) >= 32 {
			return v160.ErrCapacity
		}
		p.replies = append(p.replies, compactProbeReply{lane: lane, token: f.Offset, expires: time.Now().Add(5 * time.Second)})
	} else if q := p.waiting[f.Offset]; q != nil && q.lane == lane {
		delete(p.waiting, f.Offset)
		io.lanes[lane].probeRTT = time.Since(q.start)
		io.lanes[lane].probeAt = time.Now()
		io.lanes[lane].trace.probe.observe(time.Since(q.start), 0, 1, false)
		io.traceEvent(lane, f.Offset, "probe_pong_received", time.Now(), time.Since(q.start))
		q.done <- nil
	}
	return nil
}
func (p *compactProbes) publish(ctx context.Context, io *compactSessionIO, lane int, kind v160.Kind, token uint64, expiry time.Time, waitReason *string) error {
	markWait := func(reason string) {
		key := reason
		if reason == string(compactWriterApplication) {
			key = compactPublicationClasses[io.lanes[lane].publicationClass]
		}
		if key != *waitReason {
			io.traceProbe(lane, token, 0, compactProbeKind(kind), "wait_"+reason, time.Now(), 0)
			*waitReason = key
		}
	}
	if work := io.writerBusy[lane]; work != compactWriterIdle && !io.canShareControl(lane) {
		markWait(string(work))
		return v160.ErrCapacity
	}
	if err := io.writable(ctx, lane, false, io.canShareControl(lane)); err != nil {
		if errors.Is(err, v160.ErrCapacity) {
			markWait("writable_slot")
		}
		return err
	}
	w, seq, err := io.channel.Send([]v160.Frame{{Kind: kind, Offset: token}})
	if err != nil {
		if errors.Is(err, v160.ErrCapacity) {
			markWait("record_credit")
		}
		return err
	}
	// Probe receipts are not bulk or per-path delivery estimator samples.
	if io.asyncControl != nil {
		err = io.asyncControl.submit(ctx, lane, w, false, func(e error) error {
			return p.completePublication(io, lane, kind, token, seq, expiry, e)
		}, &compactProbePublication{token: token, record: seq, kind: compactProbeKind(kind)})
	} else {
		err = io.publish(ctx, lane, w, false)
	}
	if err != nil {
		_ = io.channel.Abandon(seq)
		if errors.Is(err, v160.ErrCapacity) {
			markWait("publication_admission")
		}
		return err
	}
	stage := "probe_ping_submitted"
	if kind == v160.AccountPong {
		stage = "probe_pong_submitted"
	}
	io.traceEvent(lane, token, stage, time.Now(), 0)
	io.traceProbe(lane, token, seq, compactProbeKind(kind), "submitted", time.Now(), 0)
	p.publications[seq] = expiry
	return nil
}

// collect calls this callback for success or a capacity refusal with NO
// durable reservation. A charged/ambiguous APPEND fails the session before
// reaching this callback; never replay such a publication here.
func (p *compactProbes) completePublication(io *compactSessionIO, lane int, kind v160.Kind, token, seq uint64, expiry time.Time, e error) error {
	if e == nil {
		return nil
	}
	delete(p.publications, seq)
	if err := io.channel.Abandon(seq); err != nil {
		return err
	}
	now := time.Now()
	if kind == v160.AccountPong && now.Before(expiry) && len(p.replies) < 32 {
		p.replies = append(p.replies, compactProbeReply{lane: lane, token: token, expires: expiry})
	}
	if kind == v160.AccountPing {
		if q := p.waiting[token]; q != nil {
			delete(p.waiting, token)
			if errors.Is(e, v160.ErrCapacity) && q.ctx.Err() == nil && now.Before(expiry) && len(p.deferred) < 32 {
				// Retain the requested account, token, start and original
				// deadline. Retry only after the owner has released the
				// failed writer and can perform normal rotation/admission.
				io.traceProbe(lane, token, seq, compactProbeKind(kind), "retry_pre_reservation_capacity", now, 0)
				p.deferred = append(p.deferred, q)
			} else {
				q.done <- e
			}
		}
	}
	return nil
}

func (p *compactProbes) step(ctx context.Context, io *compactSessionIO) (bool, error) {
	now := time.Now()
	progress := false
	for seq, expiry := range p.publications {
		if !io.channel.HasPending(seq) {
			delete(p.publications, seq)
		} else if !now.Before(expiry) {
			if err := io.channel.Abandon(seq); err != nil {
				return false, err
			}
			delete(p.publications, seq)
		}
	}
	for token, q := range p.waiting {
		if q.ctx.Err() != nil || !now.Before(q.expires) {
			delete(p.waiting, token)
			io.traceEvent(q.lane, token, "probe_timeout", now, now.Sub(q.start))
			q.done <- context.DeadlineExceeded
		}
	}
	for n, limit := 0, min(4, len(p.replies)); n < limit && len(p.replies) > 0 && len(p.publications) < 64; n++ {
		r := p.replies[0]
		if now.Before(r.expires) {
			err := p.publish(ctx, io, r.lane, v160.AccountPong, r.token, r.expires, &r.waitReason)
			if errors.Is(err, v160.ErrCapacity) {
				p.replies = append(p.replies[1:], r)
				continue
			}
			if err != nil {
				return progress, err
			}
			progress = true
		}
		p.replies = p.replies[1:]
	}
	for len(p.deferred) < 32 {
		select {
		case q := <-p.requests:
			p.deferred = append(p.deferred, q)
		default:
			goto drained
		}
	}
drained:
	count := min(4, len(p.deferred))
	for n := 0; n < count && len(p.waiting) < 32 && len(p.publications) < 64; n++ {
		q := p.deferred[0]
		p.deferred = p.deferred[1:]
		if q.ctx.Err() != nil {
			continue
		}
		for i := 0; i < len(io.lanes); i += 2 {
			if io.lanes[i].writer.id == q.account {
				q.lane = i
				break
			}
		}
		if q.lane < 0 {
			q.done <- ErrProtocol
			continue
		}
		expiry := q.start.Add(5 * time.Second)
		if d, ok := q.ctx.Deadline(); ok {
			expiry = minTime(expiry, d)
		}
		if !now.Before(expiry) {
			q.done <- context.DeadlineExceeded
			continue
		}
		q.expires = expiry
		err := p.publish(ctx, io, q.lane, v160.AccountPing, q.token, expiry, &q.waitReason)
		if errors.Is(err, v160.ErrCapacity) {
			p.deferred = append(p.deferred, q)
			continue
		}
		if err != nil {
			q.done <- err
			return progress, err
		}
		io.traceEvent(q.lane, q.token, "probe_requested", q.start, 0)
		p.waiting[q.token] = q
		progress = true
	}
	return progress, nil
}
