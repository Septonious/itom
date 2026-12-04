package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"

	"itom.local/mailstream/v160"
)

// Only the session owner mutates the roster. A newly granted path can receive
// immediately. The server enables publication on it only after the client has
// authenticated the offer and opened its own four roles.
type liveRoster struct {
	remoteDemandUntil, nextDemand time.Time
	snapshots                     chan chan []*compactMailbox
	configs                       map[string]MailAccount
	maximum                       int // negotiated ceiling; zero retains legacy fixture behavior
	discovery                     *CompactDiscovery
	expand                        func(v160.Key, bool) string
	expandDetailed                func(v160.Key, bool) CompactGrantDecision
	trace                         CompactRosterTrace
	ready                         chan openedAccount
	joined                        []openedAccount
	wg                            sync.WaitGroup
	cancel                        context.CancelFunc
	next                          time.Time
	epoch                         uint64
	pending                       string
	offer, ack, opening           bool
}
type openedAccount struct {
	id       string
	roles    [4]*compactMailbox
	borrowed bool
	err      error
}

func (g *openedAccount) close(d *CompactDiscovery) {
	for _, m := range g.roles {
		if m != nil {
			m.close()
		}
	}
	if g.borrowed {
		d.release(g.id)
	}
}
func (r *liveRoster) stop() {
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
	select {
	case g := <-r.ready:
		g.close(r.discovery)
	default:
	}
}
func (r *liveRoster) closeJoined() {
	for i := range r.joined {
		r.joined[i].close(r.discovery)
	}
}
func (r *liveRoster) open(s *Session, io *compactSessionIO) {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	r.cancel, r.opening = cancel, true
	id := r.pending
	cfg, registry, client := r.configs[id], io.candidate.owner.registry, !s.server
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer cancel()
		g := openedAccount{id: id}
		if r.discovery != nil {
			g.roles[1], g.borrowed, g.err = r.discovery.claim(ctx, id)
		}
		for i := range g.roles {
			if g.err != nil {
				break
			}
			if g.roles[i] == nil {
				g.roles[i], g.err = openCompactStartupRole(ctx, s.ctx, cfg, registry, client)
			}
		}
		if g.err == nil && g.borrowed {
			r.discovery.adopt(id, g.roles[1])
		}
		r.ready <- g
	}()
}

func (r *liveRoster) advance(s *Session, io *compactSessionIO, demand bool) (bool, error) {
	now := time.Now()
	if !s.server && demand && !now.Before(r.nextDemand) && len(io.grant) < len(r.configs) && (r.maximum == 0 || len(io.grant) < r.maximum) {
		err := s.trySend(frame{kind: frameGrantDemand, offset: 1}, true)
		if err == nil {
			r.trace.DemandSent++
			r.nextDemand = now.Add(2 * time.Second)
		} else if !errors.Is(err, ErrCapacity) {
			return false, err
		}
	}
	if s.server && (r.expand != nil || r.expandDetailed != nil) && r.pending == "" && !now.Before(r.next) {
		r.next = now.Add(time.Second)
		want := demand || now.Before(r.remoteDemandUntil)
		var decision CompactGrantDecision
		if r.expandDetailed != nil {
			decision = r.expandDetailed(io.candidate.lease.Key, want)
		} else {
			decision.Account = r.expand(io.candidate.lease.Key, want)
			decision.Demand = want
			decision.Reason = "legacy_callback"
		}
		decision.AtUS = now.UnixMicro()
		r.trace.Decisions++
		r.trace.LastDecision = decision
		if id := decision.Account; id != "" {
			if _, known := r.configs[id]; !known || io.grant[id] {
				return false, v160.ErrProtocol
			}
			r.pending = id
			r.epoch++
			r.next = now
		}
	}
	if r.pending != "" && !io.grant[r.pending] && !r.opening && !now.Before(r.next) {
		r.trace.OpenAttempts++
		r.open(s, io)
	}
	grew := false
	select {
	case g := <-r.ready:
		r.opening = false
		if g.err != nil {
			r.trace.OpenFailures++
			g.close(r.discovery)
			r.next = now.Add(2 * time.Second)
			return false, nil
		}
		io.grant[g.id] = true
		if err := io.addAccount(g.roles[0], g.roles[1], g.roles[2], g.roles[3], false); err != nil {
			delete(io.grant, g.id)
			g.close(r.discovery)
			return false, err
		}
		r.trace.Opened++
		r.joined = append(r.joined, g)
		grew = true
		if s.server {
			io.lanes[len(io.lanes)-1].standby = true
			io.lanes[len(io.lanes)-2].standby = true
			r.offer = true
		} else {
			r.ack = true
		}
	default:
	}
	if r.offer || r.ack {
		f := frame{kind: frameGrantAck, offset: r.epoch}
		if r.offer {
			f.kind = frameGrantUpdate
			f.data = []byte(r.pending)
		}
		err := s.trySend(f, true)
		if err == nil {
			if r.ack {
				r.trace.AcksSent++
				r.pending = ""
			} else {
				r.trace.OffersSent++
			}
			r.offer, r.ack = false, false
		} else if !errors.Is(err, ErrCapacity) {
			return grew, err
		}
	}
	if !r.opening {
		select {
		case reply := <-r.snapshots:
			roles := make([]*compactMailbox, 0, 2*len(io.lanes))
			for i := range io.lanes {
				roles = append(roles, io.lanes[i].reader, io.lanes[i].writer)
			}
			reply <- roles
		default:
		}
	}
	return grew, nil
}
func (r *liveRoster) receive(s *Session, io *compactSessionIO, f v160.Frame) error {
	if f.Offset == 0 {
		return v160.ErrProtocol
	}
	if f.Kind == v160.GrantDemand {
		if !s.server || f.Offset != 1 {
			return v160.ErrProtocol
		}
		r.trace.DemandReceived++
		r.remoteDemandUntil = time.Now().Add(3 * time.Second)
		return nil
	}
	if f.Kind == v160.Grant {
		if s.server {
			return v160.ErrProtocol
		}
		if f.Offset <= r.epoch {
			return nil
		}
		id := string(f.Payload)
		if f.Offset != r.epoch+1 || r.pending != "" || io.grant[id] || r.configs[id].ID != id || id == "" || (r.maximum > 0 && len(io.grant) >= r.maximum) {
			return v160.ErrProtocol
		}
		r.trace.OffersReceived++
		r.epoch, r.pending, r.next = f.Offset, id, time.Time{}
		return nil
	}
	if !s.server || f.Offset > r.epoch {
		return v160.ErrProtocol
	}
	if f.Offset == r.epoch && r.pending != "" {
		// ACK can arrive only after the new roles are installed and the
		// authenticated offer has been queued. Leave the reservation fenced otherwise.
		if !io.grant[r.pending] || r.offer {
			return v160.ErrProtocol
		}
		for i := range io.lanes {
			if io.lanes[i].writer.id == r.pending {
				io.lanes[i].standby = false
			}
		}
		r.trace.AcksReceived++
		r.pending = ""
	}
	return nil
}
