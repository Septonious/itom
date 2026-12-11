package mailstream

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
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
	ParallelFeedback bool `json:"parallel_feedback,omitempty"`
	// HybridData, when set by the server grant, promotes the DNS lane in an
	// account-bearing profile from feedback-only to a data-capable auxiliary
	// carrier (NewDNSAuthority/NewDNSCarrier with hybrid=true). Default off:
	// the DNS lane stays feedback-only and behaviour is unchanged. The existing
	// sendHybrid policy routes eligible frames once a carrier is attached.
	HybridData bool `json:"hybrid_data,omitempty"`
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
	p := md.Profile{Embedded: true, ProtocolVersion: 4, Domain: c.Domain, ClientID: uid, Adaptive: true, Automatic: true, GroupSize: 1, GroupCount: len(c.Resolvers), Window: 8, TimeoutMS: 800, DefaultAction: "tunnel"}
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
	feedbackOnly bool
	parallelFeedback bool
	feedbackMu sync.Mutex
	feedbackSessions map[uint32]*Session
	requestNext,responseNext time.Time
	wireTxBytes,wireRxBytes atomic.Uint64
	limited atomic.Uint64
	requestLimited,responseLimited,invalidSize atomic.Uint64
	queries, txtQueries, responses, refused, writeErrors atomic.Uint64
	engine *md.Server
	users  map[uint32]*PacketLanes
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

func NewDNSAuthority(parent context.Context, config DNSConfig, keys map[string][]byte, hybrid bool) (*DNSAuthority, error) {
	return newDNSAuthority(parent, config, keys, hybrid, false, false)
}

// Probe-only authority registers the usual per-user credentials but exposes
// no byte stream or packet lane. Only existing authenticated diagnostics work.
func NewDNSProbeAuthority(parent context.Context, config DNSConfig, keys map[string][]byte) (*DNSAuthority, error) {
	return newDNSAuthority(parent, config, keys, false, true, false)
}

func NewDNSFeedbackAuthority(parent context.Context, config DNSConfig, keys map[string][]byte) (*DNSAuthority,error) {
	return newDNSAuthority(parent,config,keys,false,true,true)
}

func newDNSAuthority(parent context.Context, config DNSConfig, keys map[string][]byte, hybrid, probesOnly, feedbackOnly bool) (*DNSAuthority, error) {
	if len(keys) == 0 || len(keys) > 10 {
		return nil, ErrProtocol
	}
	ctx, cancel := context.WithCancel(parent)
	a := &DNSAuthority{ctx:ctx,cancel:cancel,users:map[uint32]*PacketLanes{},feedbackOnly:feedbackOnly,parallelFeedback:config.ParallelFeedback,feedbackSessions:map[uint32]*Session{}}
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
		if probesOnly {
			continue
		}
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
	if feedbackOnly {
		a.engine,e = md.NewRestrictedFeedbackServer(domain,string(raw),a.exchangeFeedback)
		if e==nil {a.engine.EnableDNSDiagnostic(a.allowDNSDiagnostic)}
	} else {
		a.engine,e = md.NewRestrictedServer(domain,string(raw),a.dial)
	}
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
// DNSAuthorityStats records aggregate DNS outcomes, never names, payloads or credentials.
type DNSAuthorityStats struct {
	WireTxBytes uint64 `json:"wire_tx_bytes"`
	WireRxBytes uint64 `json:"wire_rx_bytes"`
	Limited uint64 `json:"limited"`
	RequestLimited uint64 `json:"request_limited"`
	ResponseLimited uint64 `json:"response_limited"`
	InvalidSize uint64 `json:"invalid_size"`
	Queries uint64 `json:"queries"`
	TXTQueries uint64 `json:"txt_queries"`
	Responses uint64 `json:"responses"`
	Refused uint64 `json:"refused"`
	WriteErrors uint64 `json:"write_errors"`
}
func (a *DNSAuthority) Stats() DNSAuthorityStats {
	return DNSAuthorityStats{WireTxBytes:a.wireTxBytes.Load(),WireRxBytes:a.wireRxBytes.Load(),Limited:a.limited.Load(),RequestLimited:a.requestLimited.Load(),ResponseLimited:a.responseLimited.Load(),InvalidSize:a.invalidSize.Load(),Queries: a.queries.Load(), TXTQueries: a.txtQueries.Load(), Responses: a.responses.Load(), Refused: a.refused.Load(), WriteErrors: a.writeErrors.Load()}
}
type countedDNSWriter struct {
	dns.ResponseWriter
	a *DNSAuthority
}
func (w countedDNSWriter) WriteMsg(m *dns.Msg) error {
	if w.a.feedbackOnly {
		m.Truncate(512)
		if m.Len()>512 {w.a.invalidSize.Add(1);w.a.limited.Add(1);return ErrCapacity}
		if !w.a.admitFeedbackResponse(m.Len()+md.EmbeddedWireOverhead) {w.a.responseLimited.Add(1);w.a.limited.Add(1);return ErrCapacity}
	}
	err := w.ResponseWriter.WriteMsg(m)
	if err != nil {
		w.a.writeErrors.Add(1)
	} else {
		w.a.responses.Add(1)
		if w.a.feedbackOnly {w.a.wireTxBytes.Add(uint64(m.Len()+96))}
		if m.Rcode == dns.RcodeRefused {
			w.a.refused.Add(1)
		}
	}
	return err
}
func (a *DNSAuthority) Handler() dns.Handler {
	return dns.HandlerFunc(func(w dns.ResponseWriter, m *dns.Msg) {
		a.queries.Add(1)
		if m != nil && len(m.Question) == 1 && m.Question[0].Qtype == dns.TypeTXT {
			a.txtQueries.Add(1)
		}
		if a.feedbackOnly {
			if m!=nil {a.wireRxBytes.Add(uint64(m.Len()+96))}
			// Aggregate authority protection, including all users and all
			// ordinary DNS requests on this listener. Excess ingress cannot
			// be controlled here, but it does not produce further replies.
			if _,ok:=w.RemoteAddr().(*net.UDPAddr); !ok || m==nil || m.Len()>512 {a.invalidSize.Add(1);a.limited.Add(1);return}
			if !a.admitFeedbackRequest(m.Len()+md.EmbeddedWireOverhead) {a.requestLimited.Add(1);a.limited.Add(1);return}
			m = m.Copy()
			if opt := m.IsEdns0(); opt != nil {
				opt.SetUDPSize(512)
			}
		}
		a.engine.ServeDNS(countedDNSWriter{ResponseWriter: w, a: a}, m)
	})
}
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
// Conservative diagnostic ceiling, across the entire hybrid client rather than per resolver.
const hybridDNSWireQPS = 32

const hybridDNSSilence = 1200 * time.Millisecond
const hybridDNSOutage = 4 * time.Second

// The authenticated-progress-lost teardown scales with observed control RTT, the
// same reasoning as RC39's coexistence fix: a fixed 4 s outage tears down a
// slow-but-alive engine on a high-RTT / near-dead-uplink link, and rebuilding
// meets the same conditions (churn). Scale the outage with RTT (floored at the
// 4 s base, capped), tear down only when the wire also shows death (lost quorum,
// or socket / invalid-reply errors — generation-relative on a fresh engine), and
// otherwise ride out on a still-delivering wire until a hard grace cap. During
// the ride-out the lane stays degraded (zero capacity), so hybrid traffic uses
// mail; the engine is not churned.
const hybridDNSOutageRTTMultiple = 5
const hybridDNSOutageCap = 20 * time.Second
const hybridDNSLiveWireGrace = 25 * time.Second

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
	if hybrid {
		p.EmbeddedWireQPS = hybridDNSWireQPS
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
	var delays, probeFloors, readDelays []float64
	var txSlots, txRate, rxSlots, rxRate float64
	for _, h := range snapshot {
		if !h.Healthy || h.RTTMS <= 0 {
			continue
		}
		status.Healthy++
		delays = append(delays, h.RTTMS)
		if h.ProbeFloorMS > 0 {
			probeFloors = append(probeFloors, h.ProbeFloorMS)
		}
		if h.RXRTTMS > 0 {
			readDelays = append(readDelays, h.RXRTTMS)
		}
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
	if len(probeFloors) > 0 {
		slices.Sort(probeFloors)
		status.ProbeFloorMillis = max(1, int64(probeFloors[len(probeFloors)/2]))
	}
	if len(readDelays) > 0 {
		slices.Sort(readDelays)
		status.ReadRTTMillis = max(1, int64(readDelays[len(readDelays)/2]))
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
	paths:=engine.HealthSnapshot()
 quality := healthyPaths(paths, total, data, reads, up, down)
 quality.Resolvers=make([]ResolverDiagnostic,0,len(paths))
 for _,h:=range paths {
  quality.Resolvers=append(quality.Resolvers,ResolverDiagnostic{Endpoint:h.Endpoint,Healthy:h.Healthy,RTTMS:h.RTTMS,MinRTTMS:h.MinRTTMS,VarianceMS:h.RTTVarianceMS,LossPercent:h.RecentLossPercent,Transport:h.Transport,Queries:h.Queries,Replies:h.Replies,Timeouts:h.Timeouts,Errors:h.DNSErrors+h.InvalidReplies+h.SocketErrors,InFlight:h.WireInFlight,Queued:h.Queued,Capacity:h.Capacity,CheckedAtMS:h.Checked.UnixMilli()})
 }
 quality.RateSampledAtMS=time.Now().UnixMilli()
	stats := engine.Stats()
	applyDNSStats(&quality, stats)
	if stats.WireQPSLimit > 0 {
		// Directional upper bounds; the physical query ledger is shared.
		quality.CapacityBPS = min(quality.CapacityBPS, int64(stats.WireQPSLimit)*int64(up)*8)
		quality.RXCapacityBPS = min(quality.RXCapacityBPS, int64(stats.WireQPSLimit)*int64(down)*8)
	}
	return quality
}

func applyDNSStats(quality *AuxiliaryStatus, stats md.Stats) {
	quality.WireTxBytes,quality.WireRxBytes=stats.WireTxBytes,stats.WireRxBytes
	quality.WireQueries, quality.WireReplies = stats.WireQueries, stats.WireReplies
	quality.Timeouts, quality.DNSErrors = stats.Timeouts, stats.DNSErrors
	quality.InvalidReplies, quality.SocketErrors, quality.Retries = stats.InvalidReplies, stats.SocketErrors, stats.Retries
	quality.WireAttempts, quality.WireQPSLimit = stats.WireAttempts, stats.WireQPSLimit
	quality.AuthControlRTTMS, quality.AuthReadRTTMS = stats.AuthControlRTTMS, stats.AuthReadRTTMS
	quality.LocalPacingCancels, quality.AuthenticatedAgeMS, quality.LastSocketError = stats.LocalPacingCancels, stats.AuthenticatedAgeMS, stats.LastSocketError
}
func (c *DNSCarrier) supervise() {
	total := len(c.profile.ResolverPool())
	retrying := false
	generation := 0
	last := AuxiliaryStatus{Configured: true, Total: total}
	var previous *AuxiliaryGenerationSummary
	profile := c.profile
	for c.ctx.Err() == nil {
		generation++
		last = AuxiliaryStatus{Configured: true, State: "connecting", Total: total, EngineGeneration: generation, WireQPSLimit: profile.EmbeddedWireQPS, PreviousGeneration: previous}
		c.SetStatus(last)
		engine, err := md.NewClientContext(c.ctx, profile, c.protector)
		if err == nil {
			last = engineQuality(engine, total)
			last.EngineGeneration = generation
			last.PreviousGeneration = previous
			if last.Healthy < (total+1)/2 {
				err = ErrCapacity
				last.FailureReason = "insufficient_verified_resolvers"
			} else {
				ctx, cancel := context.WithTimeout(c.ctx, 4*time.Second)
				err = engine.Probe(ctx)
				cancel()
				last = engineQuality(engine, total)
					last.EngineGeneration = generation
				last.PreviousGeneration = previous
				if err != nil {
					last.FailureReason = "authenticated_session_probe_failed"
				}
			}
			if err == nil {
				// Stateless verification and the session echo are not yet a usable lane.
				last.State = "connecting"
				c.SetStatus(last)
				last = c.runEngine(engine, total, generation, previous)
				c.Disconnect()
				engine.Close()
				retrying = true
			} else {
				engine.Close()
				if retrying {
					break
				}
				retrying = true
			}
		} else {
			last.FailureReason = "resolver_discovery_failed"
			var discovery *md.ResolverDiscoveryError
			if errors.As(err, &discovery) {
				applyDNSStats(&last, discovery.Snapshot)
			}
			if retrying {
				break
			}
			retrying = true
		}
		last.State = "connecting"
		c.SetStatus(last)
		previous = &AuxiliaryGenerationSummary{Generation: generation, FailureReason: last.FailureReason, WireAttempts: last.WireAttempts, WireQueries: last.WireQueries, WireReplies: last.WireReplies, Timeouts: last.Timeouts, SocketErrors: last.SocketErrors, InvalidReplies: last.InvalidReplies, LastSocketError: last.LastSocketError}
		if profile.EmbeddedWireQPS > 0 && last.WireQPSLimit > 0 {
			profile.EmbeddedWireQPS = min(profile.EmbeddedWireQPS, last.WireQPSLimit)
		}
		// Pause after an established outage rather than continuing to issue DNS
		// requests at an unhealthy path. Preserve the existing single retry.
		cooldown := time.Second
		if c.profile.EmbeddedWireQPS > 0 {
			cooldown = 3 * time.Second
			if last.FailureReason == "authenticated_progress_lost" || last.FailureReason == "no_feedback_lane" || last.FailureReason == "no_verified_resolvers" {
				cooldown = 10 * time.Second
			}
		}
		timer := time.NewTimer(cooldown)
		select {
		case <-timer.C:
		case <-c.ctx.Done():
			timer.Stop()
			return
		}
	}
	if c.ctx.Err() == nil {
		last.State = "failed"
		last.CapacityBPS, last.RXCapacityBPS = 0, 0
		c.SetStatus(last)
	}
}
func (c *DNSCarrier) runEngine(engine *md.Client, total, generation int, previous *AuxiliaryGenerationSummary) AuxiliaryStatus {
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	var workers sync.WaitGroup
	var opening [auxiliaryLaneCount]bool
	var mu sync.Mutex
	nextLane, openingCount := 0, 0
	open := func() {
		mu.Lock()
		defer mu.Unlock()
		for range auxiliaryLaneCount {
			if openingCount >= 2 {
				break
			}
			n := nextLane
			nextLane = (nextLane + 1) % auxiliaryLaneCount
			// One active lane per class is sufficient for the low-rate hybrid
			// baseline. Retain all lanes in DNS-only mode.
			if c.profile.EmbeddedWireQPS > 0 && n != 0 && n != feedbackLanes && n != feedbackLanes+interactiveLanes {
				continue
			}
			if opening[n] || c.HasLane(n) {
				continue
			}
			opening[n] = true
			openingCount++
			workers.Go(func() {
				defer func() { mu.Lock(); opening[n] = false; openingCount--; mu.Unlock() }()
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
	var guard hybridDNSGuard
	nextOpen := time.Now().Add(250 * time.Millisecond)
	for {
		select {
		case <-ctx.Done():
			return c.Status()
		case now := <-ticker.C:
			quality := engineQuality(engine, total)
			if limit := guard.observe(now, quality); limit > 0 && limit < quality.WireQPSLimit {
				engine.LowerWireQPSLimit(limit)
				quality = engineQuality(engine, total)
			}
			quality.EngineGeneration = generation
			quality.PreviousGeneration = previous
			if c.profile.EmbeddedWireQPS > 0 && quality.AuthenticatedAgeMS >= hybridDNSSilence.Milliseconds() {
				quality.State = "connecting"
				quality.FailureReason = "authenticated_progress_lost"
				quality.CapacityBPS, quality.RXCapacityBPS = 0, 0
				c.SetStatus(quality)
				outage := hybridDNSOutage
				if rtt := quality.AuthControlRTTMS; rtt > 0 {
					if scaled := time.Duration(rtt) * time.Millisecond * hybridDNSOutageRTTMultiple; scaled > outage {
						outage = scaled
					}
					if outage > hybridDNSOutageCap {
						outage = hybridDNSOutageCap
					}
				}
				if quality.AuthenticatedAgeMS >= outage.Milliseconds() {
					// Tear down and rebuild only on real death evidence (lost
					// quorum, or socket / invalid-reply errors) or after a hard
					// grace cap. A still-delivering wire with clean counters rides
					// out: the lane stays degraded (mail carries hybrid traffic)
					// rather than churning generations on transient high-RTT loss.
					wireAlive := quality.SocketErrors == 0 && quality.InvalidReplies == 0 && quality.Healthy >= (total+1)/2
					if !wireAlive || quality.AuthenticatedAgeMS >= hybridDNSLiveWireGrace.Milliseconds() {
						return quality
					}
				}
				// Do not open more lanes during a period of missing responses.
				continue
			}
			feedback := false
			for n := 0; n < feedbackLanes; n++ {
				feedback = feedback || c.HasLane(n)
			}
			if quality.Healthy == 0 || !feedback {
				if absent.IsZero() {
					absent = now
				}
				quality.State = "connecting"
				if quality.Healthy == 0 {
					quality.FailureReason = "no_verified_resolvers"
				} else {
					quality.FailureReason = "no_feedback_lane"
				}
				if now.Sub(absent) >= 8*time.Second {
					c.SetStatus(quality)
					return quality
				}
			} else {
				absent = time.Time{}
			}
			c.SetStatus(quality)
			if !now.Before(nextOpen) {
				open()
				nextOpen = now.Add(250 * time.Millisecond)
			}
		}
	}
}

// The authority protects the entire listener, not each resolver or user.
// Request admission and response egress use separate byte ledgers. Ingress
// rejected after arrival cannot be retroactively removed from the network.
func (a *DNSAuthority) admitFeedbackRequest(charge int) bool {
	a.feedbackMu.Lock()
	defer a.feedbackMu.Unlock()
	return md.AdmitEmbeddedWire(time.Now(),&a.requestNext,charge,md.EmbeddedUploadBPS)
}
func (a *DNSAuthority) BindFeedbackSession(uid string,s *Session) {
	if !a.feedbackOnly || s==nil { return }
	n,e:=strconv.ParseUint(uid,10,32)
	if e!=nil {return}
	a.feedbackMu.Lock()
	s.feedbackParallel.Store(a.parallelFeedback)
	a.feedbackSessions[uint32(n)]=s
	a.feedbackMu.Unlock()
}
func (a *DNSAuthority) UnbindFeedbackSession(uid string,s *Session) {
	if !a.feedbackOnly {return}
	n,e:=strconv.ParseUint(uid,10,32)
	if e!=nil {return}
	a.feedbackMu.Lock()
	if a.feedbackSessions[uint32(n)]==s {
		delete(a.feedbackSessions,uint32(n))
	}
	a.feedbackMu.Unlock()
}
func (a *DNSAuthority) exchangeFeedback(uid uint32,data []byte)([]byte,error) {
	if len(data)<17 || len(data)>17+feedbackCompactMax {return nil,ErrProtocol}
	a.feedbackMu.Lock()
	s:=a.feedbackSessions[uid]
	a.feedbackMu.Unlock()
	if s==nil || s.ctx.Err()!=nil || SessionID(data[:16])!=s.cipher.id {return nil,ErrAuth}
	lease:=data[16]
	if lease>24 || lease>0 && lease<12 {return nil,ErrProtocol}
	if lease==0 {s.feedbackLeaseMS.Store(-1)} else {s.feedbackLeaseMS.Store(int64(lease)*10)}
	s.noteDNSFeedback()
	if err:=s.acceptDNSFeedback(data[17:]);err!=nil {s.feedbackEnabled.Store(false);return nil,err}
	return s.takeDNSFeedback(feedbackCompactMax),nil
}

func (a *DNSAuthority) admitFeedbackResponse(charge int) bool {
 a.feedbackMu.Lock();defer a.feedbackMu.Unlock();return md.AdmitEmbeddedWire(time.Now(),&a.responseNext,charge,md.EmbeddedDownloadBPS)
}

// A capacity test is permitted only while all normal feedback sessions are
// inactive. Each synthetic request rechecks this fence; starting a normal
// connection therefore preempts the test. No destination or dial operation.
func (a *DNSAuthority) allowDNSDiagnostic(uid uint32) bool {
	if uid==0 || a.ctx.Err()!=nil {return false}
	a.feedbackMu.Lock()
	defer a.feedbackMu.Unlock()
	for _,s:=range a.feedbackSessions {if s!=nil && s.ctx.Err()==nil {return false}}
	return true
}


// Reuse existing detached health snapshots, not another DNS probe or query.
// Deltas are scoped to one engine generation and a measured interval.
func addDNSRates(current *AuxiliaryStatus, previous AuxiliaryStatus) {
 dt:=current.RateSampledAtMS-previous.RateSampledAtMS
 if dt<=0 || previous.RateSampledAtMS<=0 {return}
 delta:=func(a,b uint64) uint64 {if a<b {return 0};return a-b}
 current.WireUploadBPS=int64(delta(current.WireTxBytes,previous.WireTxBytes))*8000/dt
 current.WireDownloadBPS=int64(delta(current.WireRxBytes,previous.WireRxBytes))*8000/dt
 current.ActualWireQPS=float64(delta(current.WireQueries,previous.WireQueries))*1000/float64(dt)
 // HealthSnapshot sorts by endpoint. Merge two sorted slices, no maps.
 j:=0
 for i:=range current.Resolvers {
  h:=&current.Resolvers[i]
  for j<len(previous.Resolvers) && previous.Resolvers[j].Endpoint<h.Endpoint {j++}
  if j<len(previous.Resolvers) && previous.Resolvers[j].Endpoint==h.Endpoint {
   p:=previous.Resolvers[j]
   h.QueryRate=float64(delta(h.Queries,p.Queries))*1000/float64(dt)
   h.ReplyRate=float64(delta(h.Replies,p.Replies))*1000/float64(dt)
  }
 }
}
