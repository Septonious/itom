package mailstream

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	md "github.com/Septonious/multidns/core"
	"github.com/miekg/dns"
)

// DNSConfig is server-owned profile data, not a local resolver setting. It
// carries no additional secret: the DNS credential is derived independently
// from the existing 256-bit ITOM user PSK. It never uses the Noise split keys.
type DNSConfig struct {
	Domain    string   `json:"domain"`
	Resolvers []string `json:"resolvers"`
}

func dnsCredential(key []byte, uid, domain string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("ITOM/Rev4/DNS/root/v1\x00" + uid + "\x00" + domain))
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func (c DNSConfig) profile(uid string, key []byte) (md.Profile, error) {
	if len(key) != 32 || len(c.Resolvers) < 1 || len(c.Resolvers) > 100 {
		return md.Profile{}, ErrProtocol
	}
	p := md.Profile{ProtocolVersion: 4, Domain: c.Domain, ClientID: uid, Adaptive: true, Automatic: true, GroupSize: 1, GroupCount: len(c.Resolvers), Window: 8, TimeoutMS: 800, DefaultAction: "tunnel"}
	for _, addr := range c.Resolvers {
		p.Groups = append(p.Groups, md.Group{Resolvers: []string{addr}})
	}
	// Canonicalize the domain before deriving the separate root credential.
	p.Key = "01000000000000000000000000000000"
	if e := p.Validate(); e != nil {
		return md.Profile{}, e
	}
	p.Key = dnsCredential(key, uid, p.Domain)
	return p, nil
}

func (c DNSConfig) Validate() error { _, e := c.profile("10000001", make([]byte, 32)); return e }

// DNSAuthority exposes only the fixed in-process ITOM packet lanes to an
// authenticated Rev4 UID. Unlike the standalone MultiDNS proxy, it cannot
// dial arbitrary hosts or ports. ITOM's own session authenticates all records.
type DNSAuthority struct {
	engine *md.Server
	users  map[uint32]*PacketLanes
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

func NewDNSAuthority(parent context.Context, config DNSConfig, keys map[string][]byte, hybrid bool) (*DNSAuthority, error) {
	if len(keys) == 0 || len(keys) > 10 {
		return nil, ErrProtocol
	}
	ctx, cancel := context.WithCancel(parent)
	a := &DNSAuthority{ctx: ctx, cancel: cancel, users: map[uint32]*PacketLanes{}}
	registry := map[string]string{}
	domain := ""
	for uid, key := range keys {
		p, e := config.profile(uid, key)
		if e != nil {
			a.Close()
			return nil, e
		}
		n, e := strconv.ParseUint(uid, 10, 32)
		if e != nil {
			a.Close()
			return nil, e
		}
		domain = p.Domain
		registry[uid] = p.Key
		lanes := NewPacketLanes(ctx, hybrid)
		// Do not invent downstream capacity. The current authenticated ITOM
		// session must report the client's measured path estimate first.
		lanes.requirePeerCapacity = true
		lanes.SetStatus(AuxiliaryStatus{State: "ready", Total: len(p.ResolverPool())})
		a.users[uint32(n)] = lanes
	}
	raw, e := json.Marshal(registry)
	if e != nil {
		a.Close()
		return nil, e
	}
	a.engine, e = md.NewRestrictedServer(domain, string(raw), a.dial)
	if e != nil {
		a.Close()
		return nil, e
	}
	a.wg.Go(func() { a.engine.Cleanup(ctx) })
	return a, nil
}

func (a *DNSAuthority) dial(uid uint32, network, target string) (net.Conn, error) {
	p := a.users[uid]
	host, port, e := net.SplitHostPort(target)
	n, parse := strconv.Atoi(port)
	if a.ctx.Err() != nil || p == nil || network != "tcp" || e != nil || parse != nil || host != "itom.carrier.invalid" || n < 1 || n > auxiliaryLaneCount {
		return nil, ErrProtocol
	}
	local, remote := net.Pipe()
	if e = p.Bind(n-1, local); e != nil {
		local.Close()
		remote.Close()
		return nil, e
	}
	return remote, nil
}
func (a *DNSAuthority) Carrier(uid string) *PacketLanes {
	n, _ := strconv.ParseUint(uid, 10, 32)
	return a.users[uint32(n)]
}
func (a *DNSAuthority) Handler() dns.Handler { return a.engine }
func (a *DNSAuthority) Close() {
	a.once.Do(func() {
		a.cancel()
		for _, p := range a.users {
			_ = p.Close()
		}
		a.wg.Wait()
	})
}

// DNSCarrier supervises one RC11 engine per client connection. The lane
// supervisor is independent of IMAP. A complete failure permits one fresh
// engine generation; failure to recover at least half the configured pool
// latches the DNS carrier off until a new connection is created.
type DNSCarrier struct {
	*PacketLanes
	profile   md.Profile
	protector md.Protector
	wg        sync.WaitGroup
	once      sync.Once
}

func NewDNSCarrier(parent context.Context, config DNSConfig, uid string, key []byte, protector md.Protector, hybrid bool) (*DNSCarrier, error) {
	p, e := config.profile(uid, key)
	if e != nil {
		return nil, e
	}
	c := &DNSCarrier{PacketLanes: NewPacketLanes(parent, hybrid), profile: p, protector: protector}
	c.wg.Go(c.supervise)
	return c, nil
}
func (c *DNSCarrier) Close() error {
	c.once.Do(func() { c.cancel(); c.wg.Wait(); _ = c.PacketLanes.Close() })
	return nil
}

func healthyPaths(snapshot []md.ResolverHealth, total, dataLimit, readLimit, uploadBytes, downloadBytes int) AuxiliaryStatus {
	status := AuxiliaryStatus{Configured: true, Total: total, State: "degraded"}
	var delays []float64
	var txSlots, txRate, rxSlots, rxRate float64
	for _, h := range snapshot {
		if !h.Healthy || h.RTTMS <= 0 {
			continue
		}
		status.Healthy++
		delays = append(delays, h.RTTMS)
		// Respect known window and RTT limits; conservative efficiency
		// allowance covers idle polls, incomplete payloads and redundancy.
		tx := float64(max(0, h.TXCapacity))
		txSlots += tx
		txRate += tx * float64(uploadBytes) * 8000 / max(20, h.RTTMS)
		if h.ReadCooldownMS == 0 {
			rx := float64(max(0, h.RXCapacity))
			if h.RXWorkers > 0 {
				rx = min(rx, float64(h.RXWorkers))
			}
			if h.Transport == "tcp" {
				rx = min(rx, 4)
			}
			rxSlots += rx
			rxRate += rx * float64(downloadBytes) * 8000 / max(20, max(h.RTTMS, h.RXRTTMS))
		}
	}
	if len(delays) > 0 {
		slices.Sort(delays)
		status.RTTMillis = max(1, int64(delays[len(delays)/2]))
	}
	if txSlots > float64(dataLimit) {
		txRate *= float64(dataLimit) / txSlots
	}
	if rxSlots > float64(readLimit) {
		rxRate *= float64(readLimit) / rxSlots
	}
	status.CapacityBPS = min(auxCapacityLimitBPS, int64(txRate*.5))
	status.RXCapacityBPS = min(auxCapacityLimitBPS, int64(rxRate*.5))
	if status.Healthy == 0 {
		status.State = "connecting"
	} else if status.Healthy >= (total+1)/2 && status.RTTMillis < 200 {
		status.State = "ready"
	}
	return status
}

func engineQuality(engine *md.Client, total int) AuxiliaryStatus {
	data, reads, up, down := engine.EmbeddedCapacityLimits()
	return healthyPaths(engine.HealthSnapshot(), total, data, reads, up, down)
}
func (c *DNSCarrier) supervise() {
	total := len(c.profile.ResolverPool())
	retrying := false
	for c.ctx.Err() == nil {
		c.SetStatus(AuxiliaryStatus{State: "connecting", Total: total})
		engine, err := md.NewClientContext(c.ctx, c.profile, c.protector)
		if err == nil {
			initial := engineQuality(engine, total)
			if initial.Healthy < (total+1)/2 {
				err = ErrCapacity
			} else {
				ctx, cancel := context.WithTimeout(c.ctx, 4*time.Second)
				err = engine.Probe(ctx)
				cancel()
			}
			if err == nil {
				c.SetStatus(initial)
				c.runEngine(engine, total)
				c.Disconnect()
				engine.Close()
				// Each established generation gets one recovery attempt, not a
				// single retry budget shared across the lifetime of the VPN.
				retrying = true
				continue
			}
			engine.Close()
		}
		if retrying {
			break
		}
		retrying = true
	}
	if c.ctx.Err() == nil {
		c.SetStatus(AuxiliaryStatus{State: "failed", Total: total})
	}
}
func (c *DNSCarrier) runEngine(engine *md.Client, total int) {
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	var workers sync.WaitGroup
	var opening [auxiliaryLaneCount]bool
	var mu sync.Mutex
	open := func() {
		mu.Lock()
		defer mu.Unlock()
		for n := 0; n < auxiliaryLaneCount; n++ {
			if opening[n] || c.HasLane(n) {
				continue
			}
			opening[n] = true
			workers.Go(func() {
				defer func() { mu.Lock(); opening[n] = false; mu.Unlock() }()
				attempt, stop := context.WithTimeout(ctx, 4*time.Second)
				defer stop()
				dial := engine.DialContext
				if n < feedbackLanes {
					dial = engine.DialFeedbackContext
				}
				conn, e := dial(attempt, "tcp", fmt.Sprintf("itom.carrier.invalid:%d", n+1))
				if e == nil {
					if ctx.Err() != nil || c.Bind(n, conn) != nil {
						conn.Close()
					}
				}
			})
		}
	}
	defer func() { cancel(); workers.Wait() }()
	open()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var absent time.Time
	nextOpen := time.Now().Add(time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			quality := engineQuality(engine, total)
			feedback := false
			for n := 0; n < feedbackLanes; n++ {
				feedback = feedback || c.HasLane(n)
			}
			if quality.Healthy == 0 || !feedback {
				if absent.IsZero() {
					absent = now
				}
				quality.State = "connecting"
				if now.Sub(absent) >= 5*time.Second {
					return
				}
			} else {
				absent = time.Time{}
			}
			c.SetStatus(quality)
			if !now.Before(nextOpen) {
				open()
				nextOpen = now.Add(time.Second)
			}
		}
	}
}
