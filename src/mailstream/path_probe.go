package mailstream

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"time"
)

// Reuse the authenticated account probe kinds, with a nonzero scope field.
// No DNS allowlist entry, delivery receipts, retransmission or probe hedges.
// Scope 1 pins both legs to an account; scope 2 uses ordinary mail selection.
const (
	pathPinned        uint32 = 1
	pathAdaptive      uint32 = 2
	pathReaderSupport uint32 = 3
	pathProbeTimeout         = 2 * time.Second
	pathProbeTarget          = "rtt.exit.itom.invalid:1"
	pathProbeLimit           = 32
)

type PathProbeResult struct {
	Token              uint64
	Account            string
	RTT                time.Duration
	Scope              byte
	Started, Completed time.Time
	Err                error
}
type pathProbePending struct {
	account string
	started time.Time
}
type pathEchoRequest struct {
	readerHints bool
	mode        uint32
	token       uint64
	account     string
	received    time.Time
	capture     *fieldCapture
}

// A lightweight snapshot of eligible committed accounts, not the full
// storage/transport snapshot. Caller provides fixed capacity.
func (s *Session) PathProbeAccounts(dst []string) []string {
	accounts, _ := s.PathProbeAccountSnapshot(dst)
	return accounts
}

// PathProbeAccountSnapshot appends eligible accounts and reports whether all
// required locks were available. A partial list contains only checked accounts.
func (s *Session) PathProbeAccountSnapshot(dst []string) ([]string, bool) {
	l, ok := s.link.(*IMAPLink)
	if !ok {
		return dst, true
	}
	var eligible [20]bool
	f := s.field.Load()
	event := FieldProbe{Kind: "sweep"}
	if !l.mu.TryLock() {
		if f != nil {
			event.Reason = "link_busy"
			f.probe(time.Now(), "", event)
		}
		return dst, false
	}
	for i, a := range l.accounts {
		if i >= len(eligible) {
			break
		}
		eligible[i] = l.pathProbeEligibleLocked(s.cipher.id, a.config.ID)
	}
	l.mu.Unlock()
	complete := true
	for i, a := range l.accounts {
		if i >= len(eligible) || !eligible[i] {
			continue
		}
		var mask uint32
		if f != nil {
			mask = 1 << uint(f.slots[a.config.ID]-1)
		}
		if !a.mu.TryLock() {
			complete = false
			event.Busy |= mask
			continue
		}
		ready := a.ready && !a.failed && a.id == s.cipher.id && a.controlWriter != nil && !a.parking.Load() && !a.scaleBlocked.Load() && !a.writerRecovering
		a.mu.Unlock()
		if ready {
			dst = append(dst, a.config.ID)
			event.Eligible |= mask
		} else {
			event.Unready |= mask
		}
	}
	if f != nil {
		f.probe(time.Now(), "", event)
	}
	return dst, complete
}

// Probe requests may not measure the transient union of a make-before-break
// grant change. Ordinary application admission keeps its existing policy.
func (l *IMAPLink) pathProbeEligibleLocked(id SessionID, account string) bool {
	if l.attached != id || l.grantChanging {
		return false
	}
	if l.adaptiveAccounts.Load() && (l.grantSession != id || !l.stableGrant[account] || l.peerSession != id) {
		return false
	}
	return (l.grantSession != id || l.grant[account]) && l.peers[account] && !l.remoteUnavailable[account] && (l.remoteActive == nil || l.remoteActive[account])
}

// Pinned diagnostics are opportunistic. They never enter the DATA writer,
// wait for an account lock, or take the last reserved interactive tag.
// This is admission-only: no retry, alternative mailbox or synthetic RTT.
func (l *IMAPLink) tryPinnedPathProbe(ctx context.Context, id SessionID, account string, wire []byte) error {
	return l.admitPinnedProbe(ctx, id, account, wire, &FieldProbe{})
}

func (l *IMAPLink) admitPinnedProbe(ctx context.Context, id SessionID, account string, wire []byte, event *FieldProbe) error {
	if ctx.Err() != nil {
		event.Reason = "closed"
		return ctx.Err()
	}
	if !l.mu.TryLock() {
		event.Reason = "link_busy"
		return ErrCapacity
	}
	if !l.pathProbeEligibleLocked(id, account) {
		event.Reason = "ineligible"
		l.mu.Unlock()
		return ErrCapacity
	}
	for _, a := range l.accounts {
		if a.config.ID != account {
			continue
		}
		if !a.mu.TryLock() {
			event.Reason = "account_busy"
			l.mu.Unlock()
			return ErrCapacity
		}
		p := a.controlWriter
		charge := len(wire)*3/2 + 512
		ready := a.ready && !a.failed && a.id == id && p != nil && !a.parking.Load() && !a.scaleBlocked.Load() && !a.writerRecovering && !a.reclaiming.Load()
		event.Interactive, event.Feedback = len(a.interactive), len(a.feedbackQueue)
		if p != nil {
			event.Tags = len(p.interactiveTags)
		}
		switch {
		case !ready:
			event.Reason = "unready"
		case event.Interactive != 0:
			event.Reason = "interactive"
		case event.Feedback != 0:
			event.Reason = "feedback"
		case cap(p.interactiveTags) < 2 || event.Tags >= cap(p.interactiveTags)-1:
			event.Reason = "reserved_tag"
		case a.spent+a.queuedBytes+charge > prototypePhysicalBudget:
			event.Reason = "bytes"
		case a.controlMessageReservationsLocked() >= controlMessageLimit:
			event.Reason = "messages"
		}
		if event.Reason != "" {
			a.mu.Unlock()
			l.mu.Unlock()
			return ErrCapacity
		}
		work := mailWork{body: bytes.Clone(wire), control: true, charge: charge, target: p, queuedAt: time.Now()}
		select {
		case a.interactive <- work:
			a.queuedBytes += charge
			a.controlQueued++
			a.mu.Unlock()
			l.mu.Unlock()
			a.sentPacket(wire)
			return nil
		default:
			event.Reason = "queue_full"
			a.mu.Unlock()
			l.mu.Unlock()
			return ErrCapacity
		}
	}
	event.Reason = "missing"
	l.mu.Unlock()
	return ErrCapacity
}

// Single scheduler owns submission. Admission is nonblocking, with one
// outstanding pinned request per account and twelve adaptive requests max.
// A saturated probe budget skips a tick instead of adding queue debt.
func (s *Session) StartPathProbe(account string, now time.Time) error {
	var event FieldProbe
	f := s.field.Load()
	err := s.startPathProbe(account, now, &event)
	if f != nil {
		event.Kind = "admitted"
		if err != nil {
			event.Kind = "declined"
			if event.Reason == "" {
				event.Reason = "send"
			}
		}
		event.ElapsedUS = time.Since(now).Microseconds()
		f.probe(now, account, event)
	}
	return err
}
func (s *Session) startPathProbe(account string, now time.Time, event *FieldProbe) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || s.server || s.ctx.Err() != nil {
		return ErrClosed
	}
	if account != "" && (!validIdentity(account) || l.account(account) == nil) {
		return ErrProtocol
	}
	if !l.mu.TryLock() {
		event.Reason = "link_busy"
		return ErrCapacity
	}
	changing := l.grantChanging
	l.mu.Unlock()
	if changing {
		event.Reason = "grant_change"
		return ErrCapacity
	}
	s.mu.Lock()
	adaptive := 0
	for _, p := range s.pathProbes {
		if account != "" && p.account == account {
			event.Reason = "outstanding"
			s.mu.Unlock()
			return ErrCapacity
		}
		if p.account == "" {
			adaptive++
		}
	}
	if len(s.pathProbes) >= pathProbeLimit || account == "" && adaptive >= 12 {
		event.Reason = "budget"
		s.mu.Unlock()
		return ErrCapacity
	}
	s.nextPing++
	token := s.nextPing
	event.Token = token
	s.pathProbes[token] = pathProbePending{account, now}
	s.mu.Unlock()
	mode := pathPinned
	if account == "" {
		mode = pathAdaptive
	}
	data := []byte(account)
	if mode == pathAdaptive && s.readerHints.Load() {
		data = l.readerHint(s.cipher.id, now)
	}
	body, e := (frame{kind: frameAccountPing, stream: mode, offset: token, data: data}).encode()
	if e == nil {
		var wire []byte
		wire, _, e = s.cipher.seal(body)
		if e == nil {
			if account == "" {
				e = l.Send(s.ctx, wire, true)
			} else {
				e = l.admitPinnedProbe(s.ctx, s.cipher.id, account, wire, event)
			}
		}
	}
	if e != nil {
		s.mu.Lock()
		delete(s.pathProbes, token)
		s.mu.Unlock()
	}
	return e
}

func (s *Session) PathProbeResults() <-chan PathProbeResult { return s.pathResults }

func (s *Session) ExpirePathProbes(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, p := range s.pathProbes {
		if now.Sub(p.started) >= pathProbeTimeout {
			delete(s.pathProbes, token)
			s.field.Load().probe(now, p.account, FieldProbe{Kind: "timeout", Token: token, ElapsedUS: now.Sub(p.started).Microseconds()})
			select {
			case s.pathResults <- PathProbeResult{Token: token, Account: p.account, Started: p.started, Completed: now, Err: context.DeadlineExceeded}:
			default:
			}
		}
	}
}

func (s *Session) handlePathProbe(f frame, seq uint64) {
	l, ok := s.link.(*IMAPLink)
	if !ok || f.offset == 0 || (f.stream != pathPinned && f.stream != pathAdaptive && f.stream != pathReaderSupport) {
		return
	}
	l.mu.Lock()
	received := l.receivedRoutes[receivedRoute{s.cipher.id, seq}]
	l.mu.Unlock()
	if received == "" {
		return
	} // not an authenticated physical mail route
	if s.seenValid[seq%replaySlots] && s.seen[seq%replaySlots] == seq {
		return
	}
	s.seen[seq%replaySlots], s.seenValid[seq%replaySlots] = seq, true
	if f.stream == pathReaderSupport {
		if !s.server && f.kind == frameAccountPong && len(f.data) == 1 && f.data[0] == readerHintVersion && l.adaptiveAccounts.Load() {
			s.readerHints.Store(true)
		}
		return
	}
	if s.server && f.kind == frameAccountPing {
		hints := f.stream == pathAdaptive && s.readerHints.Load() && len(f.data) > 0 && f.data[0] == readerHintVersion
		if hints {
			l.acceptReaderHint(s.cipher.id, f.offset, f.data, time.Now())
			f.data = nil // advisory only, never reflected in the challenge or reply
		}
		account := string(f.data)
		if f.stream == pathPinned && (account != received || !validIdentity(account)) || f.stream == pathAdaptive && account != "" {
			return
		}
		request := pathEchoRequest{readerHints: hints, mode: f.stream, token: f.offset, account: account, received: time.Now(), capture: s.field.Load()}
		select {
		case s.pathEcho <- request:
			request.observe("received", received, "")
		default:
			request.observe("echo_failed", received, "queue_full")
		}
		return
	}
	if s.server || f.kind != frameAccountPong || len(f.data) < 1 || f.data[0] < 1 || f.data[0] > 2 {
		return
	}
	var advice []byte
	if f.stream == pathAdaptive && s.readerHints.Load() && len(f.data) > 1 && f.data[1] == readerHintVersion {
		advice = f.data[1:]
		f.data = f.data[:1]
	}
	account := string(f.data[1:])
	if f.stream == pathPinned && (account != received || !validIdentity(account)) || f.stream == pathAdaptive && account != "" {
		return
	}
	now := time.Now()
	s.mu.Lock()
	p, ok := s.pathProbes[f.offset]
	if ok && p.account == account && ((account == "") == (f.stream == pathAdaptive)) {
		delete(s.pathProbes, f.offset)
		if account != "" && now.After(p.started) && now.Sub(p.started) < pathProbeTimeout {
			if a := l.account(account); a != nil {
				a.recordRound(s.cipher.id, now, now.Sub(p.started))
			}
		}
		kind := "returned"
		if now.Sub(p.started) >= pathProbeTimeout {
			kind = "late"
		}
		s.field.Load().probe(now, received, FieldProbe{Kind: kind, Token: f.offset, ElapsedUS: now.Sub(p.started).Microseconds()})
		if now.Sub(p.started) < pathProbeTimeout {
			if len(advice) > 0 {
				// Apply only a live matched reply, outside the session lock.
				defer l.acceptReaderHint(s.cipher.id, f.offset, advice, now)
			}
			select {
			case s.pathResults <- PathProbeResult{Token: f.offset, Account: account, RTT: now.Sub(p.started), Scope: f.data[0], Started: p.started, Completed: now}:
			default:
			}
		} else {
			select {
			case s.pathResults <- PathProbeResult{Token: f.offset, Account: account, Started: p.started, Completed: now, Err: context.DeadlineExceeded}:
			default:
			}
		}
	}
	s.mu.Unlock()
}

// One reusable authenticated relay stream per RU session, pipelined with a
// bounded FIFO. The exit knows only the fixed 16-byte challenge; it never
// receives mail configuration. A broken generation discards outstanding
// measurements rather than retransmitting or blocking the session reader.
func (s *Session) pathEchoLoop() {
	for {
		var first pathEchoRequest
		select {
		case <-s.ctx.Done():
			return
		case first = <-s.pathEcho:
		}
		if time.Since(first.received) >= pathProbeTimeout {
			first.observe("echo_failed", first.account, "expired")
			continue
		}
		life, cancel := context.WithTimeout(s.ctx, 60*time.Second)
		setup := time.AfterFunc(4*time.Second, cancel)
		conn, e := s.dial(life, "tcp", pathProbeTarget)
		if !setup.Stop() || e != nil || conn == nil {
			first.observe("echo_failed", first.account, "setup")
			if conn != nil {
				conn.Close()
			}
			cancel()
			// Do not repeatedly negotiate an unavailable exit at probe rate.
			timer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-s.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		s.pathEchoGeneration(life, cancel, conn, first)
		cancel()
	}
}
func (s *Session) pathEchoGeneration(ctx context.Context, cancel context.CancelFunc, conn net.Conn, first pathEchoRequest) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	pending := make(chan pathEchoRequest, pathProbeLimit)
	done := make(chan struct{})
	// Stop admission before the hard lifetime. A planned rotation drains
	// issued challenges under their original deadline. Failures still cancel.
	deadline, _ := ctx.Deadline()
	rotate := time.NewTimer(time.Until(deadline) - pathProbeTimeout - time.Second)
	defer rotate.Stop()
	go func() {
		defer close(done)
		defer close(pending)
		if err := writePathChallenges(ctx, conn, first, s.pathEcho, pending, rotate.C); err != nil {
			cancel()
		}
	}()
	defer func() { cancel(); conn.Close(); <-done }()
	l := s.link.(*IMAPLink)
	var reply [17]byte
	for {
		select {
		case <-ctx.Done():
			return
		case request, ok := <-pending:
			if !ok {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(pathProbeTimeout))
			if _, e := io.ReadFull(conn, reply[:]); e != nil || reply[0] < 1 || reply[0] > 2 || binary.BigEndian.Uint64(reply[1:9]) != request.token || binary.BigEndian.Uint64(reply[9:]) != uint64(request.mode) {
				request.observe("echo_failed", request.account, "read")
				return
			}
			request.observe("reply", request.account, "")
			if time.Since(request.received) >= pathProbeTimeout {
				continue
			}
			data := append([]byte{reply[0]}, request.account...)
			if request.readerHints && request.mode == pathAdaptive {
				data = append(data, l.readerHint(s.cipher.id, time.Now())...)
			}
			plain, e := (frame{kind: frameAccountPong, stream: request.mode, offset: request.token, data: data}).encode()
			if e != nil {
				continue
			}
			wire, _, e := s.cipher.seal(plain)
			if e != nil {
				continue
			}
			if request.mode == pathPinned {
				e = l.sendOnAccount(ctx, s.cipher.id, request.account, wire, controlMessageLimit)
			} else {
				e = l.Send(ctx, wire, true)
			}
			if e != nil {
				request.observe("echo_failed", request.account, "send")
			} else {
				request.observe("queued", request.account, "")
				if request.mode == pathAdaptive {
					s.announceReaderHints(ctx, l, request.token)
				}
			}
		}
	}
}
