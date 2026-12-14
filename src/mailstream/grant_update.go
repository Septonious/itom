package mailstream

import (
	"context"
	"slices"
	"strings"
	"time"
)

type grantRequest struct {
	version uint64
	ids     []string
}

// The grant frame carries the server's carrier-mode decision ahead of the
// account id list, so a healthy client learns IMAP-only/DNS-only/hybrid on the
// same authenticated channel that assigns its accounts. One leading byte; the
// remainder is the existing comma-joined id string.
func encodeGrant(mode CarrierMode, ids []string) []byte {
	return append([]byte{byte(mode)}, []byte(strings.Join(ids, ","))...)
}

func decodeGrant(data []byte) (CarrierMode, []string, error) {
	if len(data) < 1 || data[0] > byte(CarrierDNSOnly) {
		return 0, nil, ErrProtocol
	}
	return CarrierMode(data[0]), strings.Split(string(data[1:]), ","), nil
}

func (l *IMAPLink) knownGrant(ids []string) (map[string]bool, error) {
	if (l.adaptiveAccounts.Load() && len(ids) < 2) || len(ids) == 0 || len(ids) > len(l.accounts) || (l.accountCeiling.Load() > 0 && len(ids) > int(l.accountCeiling.Load())) {
		return nil, ErrProtocol
	}
	set := make(map[string]bool, len(ids))
	for _, name := range ids {
		if !validIdentity(name) || set[name] || l.account(name) == nil {
			return nil, ErrProtocol
		}
		set[name] = true
	}
	return set, nil
}
func (l *IMAPLink) unionGrant(id SessionID, desired map[string]bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.attached != id || l.grantSession != id {
		return ErrProtocol
	}
	union := make(map[string]bool, len(l.grant)+len(desired))
	for a := range l.grant {
		union[a] = true
	}
	for a := range desired {
		union[a] = true
	}
	l.grant = union
	l.readerAdvice.slow = [20]bool{}
	l.peakGrantUnion = max(l.peakGrantUnion, len(union))
	l.grantChanging = true
	return nil
}
func (l *IMAPLink) commitGrant(id SessionID, desired map[string]bool) {
	l.mu.Lock()
	if l.grantSession == id {
		l.grant = desired
		l.stableGrant = desired
		l.grantChanging = false
	}
	l.mu.Unlock()
}
func (s *Session) applyGrantFrame(f frame) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || f.stream != 0 || f.offset == 0 {
		return ErrProtocol
	}
	switch f.kind {
	case frameGrantAck:
		if !s.server || len(f.data) != 0 {
			return ErrProtocol
		}
		for old := s.grantAck.Load(); old < f.offset; old = s.grantAck.Load() {
			if s.grantAck.CompareAndSwap(old, f.offset) {
				break
			}
		}
		return nil
	case frameGrantUpdate:
		if s.server || s.grantRequests == nil {
			return ErrProtocol
		}
		mode, ids, err := decodeGrant(f.data)
		if err != nil {
			return err
		}
		if _, err := l.knownGrant(ids); err != nil {
			return err
		}
		l.SetCarrierMode(mode)
		if f.offset <= s.grantRequestVersion {
			return nil
		}
		s.grantRequestVersion = f.offset
		req := grantRequest{f.offset, ids}
		select {
		case <-s.grantRequests:
		default:
		}
		s.grantRequests <- req
		return nil
	}
	return ErrProtocol
}

// Server keeps standing control readers and previously attached DATA paths
// warm. Make-before-break: admit union during negotiation, then commit only
// after the peer has acknowledged its physical reconfiguration.
func (s *Session) updateGrant(ctx context.Context, ids []string) error {
	l, ok := s.link.(*IMAPLink)
	if !ok || !s.server {
		return ErrProtocol
	}
	s.grantUpdateMu.Lock()
	defer s.grantUpdateMu.Unlock()
	desired, err := l.knownGrant(ids)
	if err != nil {
		return err
	}
	mode := l.CarrierMode()
	l.mu.Lock()
	same := !l.grantChanging && len(l.stableGrant) == len(desired)
	for name := range desired {
		same = same && l.stableGrant[name]
	}
	l.mu.Unlock()
	// A prior failed union must still be negotiated, even if it happens to
	// equal the newest desired set. Do not skip an unacknowledged version. A
	// mode change with an unchanged, acknowledged grant still needs one send so
	// the client learns the new carrier mode; ensureActive is a no-op there.
	if same && s.grantAck.Load() == s.grantVersion && mode == s.lastGrantMode {
		return nil
	}
	if err = l.unionGrant(s.cipher.id, desired); err != nil {
		return err
	}
	results := make(chan error, len(ids))
	for _, name := range ids {
		a := l.account(name)
		if l.adaptiveAccounts.Load() {
			a.scaleBlocked.Store(false)
		}
		go func() { results <- a.ensureActive(ctx, s.cipher.id) }()
	}
	for range ids {
		select {
		case e := <-results:
			if e != nil {
				return e
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ctx.Done():
			return ErrClosed
		}
	}
	s.grantVersion++
	version := s.grantVersion
	if err = s.send(ctx, frame{kind: frameGrantUpdate, offset: version, data: encodeGrant(mode, ids)}, true); err != nil {
		return err
	}
	s.lastGrantMode = mode
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for s.grantAck.Load() < version {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ctx.Done():
			return ErrClosed
		case <-tick.C:
		}
	}
	if l.adaptiveAccounts.Load() {
		// Peer has acknowledged the new active set and released its roles.
		// Fence removed paths, then join accepted APPENDs and checkpoint DATA
		// before returning their physical roles. Standing CONTROL stays warm.
		for _, a := range l.accounts {
			if desired[a.config.ID] {
				continue
			}
			a.mu.Lock()
			attached := a.id == s.cipher.id && a.data != nil
			a.mu.Unlock()
			if !attached {
				continue
			}
			a.scaleBlocked.Store(true)
			for {
				e := a.scale(ctx, false)
				if e == nil {
					break
				}
				if e != ErrCapacity {
					return e
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-s.ctx.Done():
					return ErrClosed
				case <-time.After(20 * time.Millisecond):
				}
			}
		}
	}
	l.commitGrant(s.cipher.id, desired)
	return nil
}
func (s *Session) startGrantUpdates(limit int, get func() []string) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-tick.C:
				ids := slices.Clone(get())
				ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
				// A superseded proposal must not monopolize the negotiation
				// for its entire acknowledgement timeout. Preserve the union
				// and start the newest version after the current owner exits.
				joined := make(chan struct{})
				go func() {
					defer close(joined)
					watch := time.NewTicker(250 * time.Millisecond)
					defer watch.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case <-watch.C:
							if !slices.Equal(ids, get()) {
								cancel()
								return
							}
						}
					}
				}()
				target := ids
				if limit > 0 {
					target = s.link.(*IMAPLink).boundedGrantStep(ids, limit)
				}
				_ = s.updateGrant(ctx, target)
				cancel()
				<-joined
			}
		}
	}()
}
func (s *Session) grantWorker() {
	var pending *grantRequest
	for {
		if pending == nil {
			select {
			case <-s.ctx.Done():
				return
			case req := <-s.grantRequests:
				pending = &req
			}
		}
		ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
		err := s.applyLiveGrant(ctx, *pending)
		cancel()
		if err == nil {
			pending = nil
			continue
		}
		select {
		case <-s.ctx.Done():
			return
		case req := <-s.grantRequests:
			pending = &req
		case <-time.After(time.Second):
		}
	}
}
func (s *Session) applyLiveGrant(ctx context.Context, req grantRequest) error {
	l, ok := s.link.(*IMAPLink)
	if !ok {
		return ErrProtocol
	}
	s.accountSetMu.Lock()
	defer s.accountSetMu.Unlock()
	desired, err := l.knownGrant(req.ids)
	if err != nil {
		return err
	}
	if err = l.unionGrant(s.cipher.id, desired); err != nil {
		return err
	}
	for _, a := range l.accounts {
		if desired[a.config.ID] {
			a.unallocated.Store(false)
		}
	}
	// Keep established paths first when a mobile controller limits the count.
	limit := int(s.activeLimit.Load())
	if limit <= 0 || limit > len(req.ids) {
		limit = len(req.ids)
	}
	target := make([]string, 0, limit)
	for _, ready := range []bool{true, false} {
		for _, name := range req.ids {
			a := l.account(name)
			a.mu.Lock()
			serving := a.ready && a.id == s.cipher.id && !a.scaleBlocked.Load()
			a.mu.Unlock()
			if serving == ready && len(target) < limit {
				target = append(target, name)
			}
		}
	}
	// Publish the intended active paths even during failed preparation.
	// This allows the server to replace a dead candidate in an unfinished grant.
	healthTarget := make(map[string]bool, len(target))
	for _, name := range target {
		healthTarget[name] = true
	}
	l.mu.Lock()
	l.healthTarget = healthTarget
	l.mu.Unlock()
	if err = s.setActiveAccountsLocked(ctx, l, target); err != nil {
		return err
	}
	l.commitGrant(s.cipher.id, desired)
	l.mu.Lock()
	l.healthTarget = nil
	l.mu.Unlock()
	for _, a := range l.accounts {
		if !desired[a.config.ID] {
			a.unallocated.Store(true)
			a.scaleBlocked.Store(true)
			a.mu.Lock()
			if !a.ready {
				a.stage = "unallocated"
			}
			a.mu.Unlock()
		}
	}
	return s.send(ctx, frame{kind: frameGrantAck, offset: req.version}, true)
}

// boundedGrantStep keeps even the make-before-break union inside the physical
// budget. Count unacknowledged preparations too. A full grant first retires
// outgoing accounts over surviving lanes. For disjoint sets keep two old
// lanes until the next round has room for two new ones. Each step uses the
// normal authenticated ACK and joins removed workers before the next step.
func (l *IMAPLink) boundedGrantStep(ids []string, limit int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(ids) < 2 || len(ids) > limit || len(l.grant)+len(ids) <= limit {
		return ids
	}
	room := limit - len(l.grant)
	next := make([]string, 0, len(ids))
	for _, name := range ids {
		if l.grant[name] {
			next = append(next, name)
		} else if room > 0 {
			next = append(next, name)
			room--
		}
	}
	if len(next) < 2 {
		for _, a := range l.accounts {
			name := a.config.ID
			if l.stableGrant[name] && !slices.Contains(next, name) {
				next = append(next, name)
				if len(next) == 2 {
					break
				}
			}
		}
	}
	return next
}
