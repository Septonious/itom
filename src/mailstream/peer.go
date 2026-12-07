package mailstream

import (
	"bytes"
	"context"
	"time"
)

type receivedRoute struct {
	id       SessionID
	sequence uint64
}

// ConfirmPeer is called only after authenticating the peer's ciphertext. An
// inbound control packet proves that account has joined the remote session.
// Local LOGIN alone does not prove remote recovery and DATA attachment ended.
func (l *IMAPLink) ConfirmPeer(packet []byte) {
	kind, id, seq, err := parseHeader(packet)
	if err != nil || kind != sealed {
		return
	}
	l.mu.Lock()
	account := l.receivedRoutes[receivedRoute{id, seq}]
	if account == "" {
		l.mu.Unlock()
		return
	}
	if l.peerSession != id {
		l.peerSession = id
		clear(l.peers)
	}
	fresh := !l.peers[account]
	l.peers[account] = true
	attached := l.attached == id
	l.mu.Unlock()
	if fresh && attached && l.client {
		for _, a := range l.accounts {
			if a.config.ID == account {
				go func() { _ = a.attach(id) }()
				break
			}
		}
	}
}

func (l *IMAPLink) peerAllows(account string, id SessionID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.adaptiveAccounts.Load() {
		return l.grantSession == id && l.grant[account]
	}
	return (l.grantSession != id || l.grant[account]) && (!l.client || l.peerSession != id || len(l.peers) == 0 || l.peers[account])
}

// accountRoute is local attachment state, not a claim about the remote peer.
// The authenticated announcement itself must travel on that account.
type accountRoute struct {
	account   string
	confirmed bool
}
type accountAnnouncer interface {
	readyRoutes(SessionID) []accountRoute
	sendRoute(context.Context, SessionID, string, []byte) error
}

func (l *IMAPLink) readyRoutes(id SessionID) []accountRoute {
	l.mu.Lock()
	confirmed := make(map[string]bool, len(l.peers))
	for k, v := range l.peers {
		confirmed[k] = v
		if l.adaptiveAccounts.Load() {
			confirmed[k] = v && l.routeAcks[k]
		}
	}
	current := l.attached
	l.mu.Unlock()
	if current != id {
		return nil
	}
	var routes []accountRoute
	for _, a := range l.accounts {
		a.mu.Lock()
		ready := a.ready && !a.failed && a.id == id && a.data != nil && a.writer != nil && a.controlWriter != nil && !a.parking.Load() && !a.scaleBlocked.Load()
		a.mu.Unlock()
		if ready {
			routes = append(routes, accountRoute{a.config.ID, confirmed[a.config.ID]})
		}
	}
	return routes
}
func (l *IMAPLink) sendRoute(ctx context.Context, id SessionID, account string, wire []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return l.sendOnAccount(ctx, id, account, wire, controlMessageLimit+controlRecoveryMessages)
}

func (l *IMAPLink) sendOnAccount(ctx context.Context, id SessionID, account string, wire []byte, limit uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	allowed := l.grantSession != id || l.grant[account]
	l.mu.Unlock()
	if !allowed {
		return ErrCapacity
	}
	for _, a := range l.accounts {
		if a.config.ID != account {
			continue
		}
		work := mailWork{body: bytes.Clone(wire), control: true, charge: len(wire)*3/2 + 512}
		a.mu.Lock()
		if !a.ready || a.failed || a.id != id || a.scaleBlocked.Load() {
			a.mu.Unlock()
			return ErrClosed
		}
		if a.spent+a.queuedBytes+work.charge > prototypePhysicalBudget || a.controlMessageReservationsLocked() >= limit {
			a.mu.Unlock()
			return ErrCapacity
		}
		queue := a.fast
		if a.controlWriter != nil && a.interactive != nil && !a.parking.Load() && !a.writerRecovering {
			queue = a.interactive
			work.target = a.controlWriter
			work.queuedAt = time.Now()
		}
		select {
		case queue <- work:
			a.queuedBytes += work.charge
			a.controlQueued++
			a.mu.Unlock()
			a.sentPacket(wire)
			return nil
		default:
			a.mu.Unlock()
			return ErrCapacity
		}
	}
	return ErrClosed
}

// Route announcements do not depend on application traffic or on bulk storage
// credit. Otherwise a full first account can prevent discovery of a free one.
// Retry the same ciphertext until remote traffic proves the account is joined.
func (s *Session) announceRoutes(link accountAnnouncer) {
	type announcement struct {
		wire []byte
		sent bool
	}
	announcements := map[string]*announcement{}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		for _, route := range link.readyRoutes(s.cipher.id) {
			old := announcements[route.account]
			if old != nil && old.sent && route.confirmed {
				continue
			}
			if old == nil {
				f := frame{kind: frameRouteReady}
				if carrier, ok := s.link.(*IMAPLink); ok && carrier.adaptiveAccounts.Load() {
					f.data = []byte(route.account)
				}
				plain, _ := f.encode()
				wire, seq, err := s.cipher.seal(plain)
				if err != nil {
					s.fail(err)
					return
				}
				if carrier, ok := s.link.(*IMAPLink); ok && carrier.adaptiveAccounts.Load() {
					carrier.mu.Lock()
					if carrier.attached == s.cipher.id {
						if carrier.routeChallenges == nil {
							carrier.routeChallenges = make(map[string]uint64)
						}
						carrier.routeChallenges[route.account] = seq
					}
					carrier.mu.Unlock()
				}
				old = &announcement{wire: wire}
				announcements[route.account] = old
			}
			if err := link.sendRoute(s.ctx, s.cipher.id, route.account, old.wire); err == nil {
				old.sent = true
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// A grant is permission to prepare, not evidence of remote role readiness.
func (l *IMAPLink) verifiedReadyCount(id SessionID) int {
	l.mu.Lock()
	names := make(map[string]bool)
	if l.attached == id && l.peerSession == id {
		for name, ok := range l.peers {
			if ok && l.routeAcks[name] && l.grant[name] {
				names[name] = true
			}
		}
	}
	l.mu.Unlock()
	n := 0
	for _, a := range l.accounts {
		if !names[a.config.ID] {
			continue
		}
		a.mu.Lock()
		ready := a.ready && !a.failed && a.id == id && a.data != nil && a.writer != nil && a.controlWriter != nil && !a.scaleBlocked.Load() && !a.parking.Load()
		a.mu.Unlock()
		if ready {
			n++
		}
	}
	return n
}

func (s *Session) handleReadyRoute(l *IMAPLink, f frame, seq uint64) bool {
	if f.stream != 0 || seq == 0 || !validIdentity(string(f.data)) {
		return false
	}
	name := string(f.data)
	l.mu.Lock()
	if l.attached != s.cipher.id || l.grantSession != s.cipher.id || !l.grant[name] || l.receivedRoutes[receivedRoute{s.cipher.id, seq}] != name {
		l.mu.Unlock()
		return false
	}
	if l.peerSession != s.cipher.id {
		l.mu.Unlock()
		return false
	}
	if f.offset != 0 && l.routeChallenges[name] != f.offset {
		l.mu.Unlock()
		return false
	}
	l.peers[name] = true
	if f.offset != 0 {
		if l.routeAcks == nil {
			l.routeAcks = make(map[string]bool)
		}
		l.routeAcks[name] = true
	}
	l.mu.Unlock()
	if f.offset != 0 {
		return true
	}
	// Never acknowledge readiness before all four local roles are attached.
	a := l.account(name)
	if a == nil {
		return true
	}
	a.mu.Lock()
	ready := a.ready && !a.failed && a.id == s.cipher.id && a.data != nil && a.writer != nil && a.controlWriter != nil && !a.scaleBlocked.Load() && !a.parking.Load()
	a.mu.Unlock()
	if !ready {
		return true
	}
	plain, _ := (frame{kind: frameRouteReady, offset: seq, data: []byte(name)}).encode()
	wire, _, err := s.cipher.seal(plain)
	if err == nil {
		_ = l.sendRoute(s.ctx, s.cipher.id, name, wire)
	}
	return true
}
