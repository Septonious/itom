package netroute

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// MailPool belongs to one profile and one provider host:port. It stores
// failures, never DNS answers. The next role always consults the current
// platform resolver. No background health checks or replacement sockets.
type MailPool struct {
	mu      sync.Mutex
	failed  [16]failure
	readers [20]readerObservation
}
type failure struct {
	addr netip.Addr
	at   time.Time
}
type mailLane struct {
	d       *Dialer
	pool    *MailPool
	turn    atomic.Uint64
	ordinal int
}

type ContextDialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

// Spread accounts and successive role opens within each address family.
// Preserve explicit pins, custom test dialers and mobile socket protection.
func (p *MailPool) ForAccount(d ContextDialer, ordinal int) ContextDialer {
	var base *Dialer
	switch v := d.(type) {
	case *Dialer:
		base = v
	case *net.Dialer:
		r := v.Resolver
		if r == nil {
			r = net.DefaultResolver
		}
		base = &Dialer{Socket: *v, Lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return r.LookupNetIP(ctx, "ip", host)
		}}
	default:
		return d
	}
	l := &mailLane{d: base, pool: p, ordinal: ordinal}
	l.turn.Store(uint64(ordinal))
	return l
}
func (l *mailLane) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return l.d.dialContext(ctx, network, address, l)
}

// A failure is a short preference against that address, never a ban.
// Preserve every current DNS answer and the original family race.
func (p *MailPool) order(ips []netip.Addr, turn uint64, now time.Time) {
	if len(ips) < 2 {
		return
	}
	slices.SortFunc(ips, netip.Addr.Compare)
	n := int(turn % uint64(len(ips)))
	slices.Reverse(ips[:n])
	slices.Reverse(ips[n:])
	slices.Reverse(ips)
	p.mu.Lock()
	defer p.mu.Unlock()
	healthy := 0
	for i, ip := range ips {
		avoid := p.slowLocked(ip, now)
		for _, e := range p.failed {
			if e.addr == ip && !now.Before(e.at) && now.Sub(e.at) < 30*time.Second {
				avoid = true
				break
			}
		}
		if !avoid {
			copy(ips[healthy+1:i+1], ips[healthy:i])
			ips[healthy] = ip
			healthy++
		}
	}
}
func (p *MailPool) record(ip netip.Addr, now time.Time, failed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	oldest := 0
	for i, e := range p.failed {
		if e.addr == ip {
			if failed {
				p.failed[i].at = now
			} else {
				p.failed[i] = failure{}
			}
			return
		}
		if e.at.Before(p.failed[oldest].at) {
			oldest = i
		}
	}
	if failed {
		p.failed[oldest] = failure{ip, now}
	}
}

func (l *mailLane) dial(ctx context.Context, network, port string, ip netip.Addr, remaining int) (net.Conn, error) {
	attempt := ctx
	// Leave some of the original connection budget to other resolved peers.
	if remaining > 1 {
		if end, ok := ctx.Deadline(); ok {
			var cancel context.CancelFunc
			attempt, cancel = context.WithTimeout(ctx, max(2*time.Second, time.Until(end)/time.Duration(remaining)))
			defer cancel()
		}
	}
	c, err := l.d.Socket.DialContext(attempt, network, net.JoinHostPort(ip.String(), port))
	if ctx.Err() == nil {
		l.pool.record(ip, time.Now(), err != nil)
	}
	return c, err
}

// Each slot describes a different account. A single slow reader, or a mix
// of fast and slow connections to the same IP, cannot demote that peer.
type readerObservation struct {
	ip        netip.Addr
	at        time.Time
	service   time.Duration
	sustained bool
}

func (l *mailLane) ObserveMailRead(peer string, now time.Time, service time.Duration) {
	addr, err := netip.ParseAddrPort(peer)
	if err != nil || l.ordinal < 0 || l.ordinal >= len(l.pool.readers) || service <= 0 {
		return
	}
	ip := addr.Addr().Unmap()
	l.pool.mu.Lock()
	defer l.pool.mu.Unlock()
	r := &l.pool.readers[l.ordinal]
	if !now.After(r.at) {
		return
	}
	*r = readerObservation{ip: ip, at: now, service: service, sustained: r.ip == ip && now.Sub(r.at) <= 3*time.Second && now.Sub(r.at) >= time.Second && r.service >= 80*time.Millisecond}
}

func (p *MailPool) slowLocked(ip netip.Addr, now time.Time) bool {
	slow, healthy := 0, 0
	for _, r := range p.readers {
		age := now.Sub(r.at)
		if !r.ip.IsValid() || age < 0 || age > 3*time.Second {
			continue
		}
		if r.ip == ip {
			if r.service < 80*time.Millisecond || !r.sustained {
				return false
			}
			slow++
		} else if r.service <= 30*time.Millisecond {
			healthy++
		}
	}
	return slow >= 2 && healthy >= 2
}
