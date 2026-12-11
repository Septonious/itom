package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"

	md "github.com/Septonious/multidns/core"
)

// DNSProbeMonitor owns a bounded independent DNS exchange loop. Feedback mode
// participates only in the session's compact logical control queues, never
// in application DATA, byte-stream lanes, or physical mail credits.
type DNSProbeMonitor struct {
	session *Session
	ctx context.Context
	cancel context.CancelFunc
	wg sync.WaitGroup
	mu sync.Mutex
	status AuxiliaryStatus
	profile md.Profile
	protector md.Protector
}

const coexistenceProbeInterval = 2 * time.Second
const coexistenceProbeTimeout = 1500 * time.Millisecond

// The authenticated control exchange rides the same tunnel as data, so its
// round-trip tracks the measured path RTT. A deadline tuned for a low-latency
// link spuriously fires on a high-RTT path (cellular, or a path whose RTT is
// momentarily inflated by a reconnection stall). Scale the per-exchange
// deadline with the observed authenticated RTT, with a floor and a cap, so a
// slow-but-alive path is not mistaken for a dead one.
const coexistenceProbeRTTMultiple = 5
const coexistenceProbeTimeoutCap = 6 * time.Second

// A run of authenticated-exchange timeouts on a wire that is still delivering
// replies with no socket or invalid-reply errors is not proof the engine is
// dead: tearing it down and rebuilding meets the same conditions and churns
// generations while the data plane was fine. Ride out such a streak, keeping
// the engine serving data with authenticated feedback admission parked, and
// concede a single rebuild only after the auth channel has been continuously
// unavailable for this long on an otherwise-live wire.
const authFeedbackGraceWindow = 25 * time.Second

// Feedback is optional, but a temporary outage must never permanently latch it off.
// A fresh engine uses the original physical ceiling. Retry after two seconds, with bounded exponential backoff; no retry is allowed after session or monitor closure.
const feedbackRediscoveryInterval = 2 * time.Second
const feedbackWireQPS = md.EmbeddedMaxQueryRate
const feedbackDiagnosticInterval = 500 * time.Millisecond

func dnsMonitorCanRetry(feedback bool, generation int) bool {
	return feedback || generation < 2
}

func NewDNSProbeMonitor(parent context.Context, config DNSConfig, uid string, key []byte, protector md.Protector) (*DNSProbeMonitor, error) {
	return newDNSMonitor(parent,config,uid,key,protector,nil)
}

func NewDNSFeedbackMonitor(parent context.Context,config DNSConfig,uid string,key []byte,protector md.Protector,session *Session)(*DNSProbeMonitor,error) {
	if session==nil || session.ctx.Err()!=nil { return nil,ErrClosed }
	return newDNSMonitor(parent,config,uid,key,protector,session)
}

func newDNSMonitor(parent context.Context,config DNSConfig,uid string,key []byte,protector md.Protector,session *Session)(*DNSProbeMonitor,error) {
	p, err := config.profile(uid, key)
	if err != nil {
		return nil, err
	}
	// Non-feedback diagnostic mode retains its original safety ceiling.
	p.EmbeddedWireQPS = hybridDNSWireQPS
	mode:="coexistence"
	if session!=nil {
		p.FeedbackOnly=true
		p.EmbeddedWireQPS=feedbackWireQPS
		session.feedbackLimit.Store(int32(md.FeedbackRecordLimit(p)))
		session.feedbackLeaseMS.Store(-1)
		session.feedbackParallel.Store(config.ParallelFeedback)
		mode="feedback"
	}
	ctx, cancel := context.WithCancel(parent)
	m := &DNSProbeMonitor{ctx:ctx, cancel:cancel, profile:p, protector:protector,session:session}
	m.status = AuxiliaryStatus{Configured:true, Mode:mode, State:"connecting", Total:len(p.ResolverPool()), WireQPSLimit:p.EmbeddedWireQPS}
	m.wg.Go(m.run)
	return m, nil
}

func (m *DNSProbeMonitor) Status() AuxiliaryStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *DNSProbeMonitor) Close() {
	m.cancel()
	m.wg.Wait()
	if m.session!=nil {m.session.feedbackEnabled.Store(false)}
}

func (m *DNSProbeMonitor) publish(s AuxiliaryStatus) {
	s.Configured = true
	s.Mode = "coexistence"
	if m.session!=nil {
		s.Mode="feedback"
		s.FeedbackCopies=m.session.DNSFeedbackStats()
		s.FeedbackAdmissible=m.session.dnsFeedbackFresh() && (s.State=="ready" || s.State=="degraded")
	}
	// No application DATA admission or secondary stream service.
	s.CapacityBPS, s.RXCapacityBPS = 0, 0
	s.TotalLimitBPS, s.DataLimitBPS = 0, 0
	m.mu.Lock()
	m.status = s
	m.mu.Unlock()
}

func (m *DNSProbeMonitor) pause(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-m.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (m *DNSProbeMonitor) pauseFeedback(timer *time.Timer,d time.Duration) bool {
	timer.Reset(d)
	defer timer.Stop()
	select {
	case <-m.ctx.Done():return false
	case <-m.session.ctx.Done():return false
	case <-m.session.feedbackWake:return true
	case <-timer.C:return true
	}
}

func (m *DNSProbeMonitor) run() {
	total := len(m.profile.ResolverPool())
	var previous *AuxiliaryGenerationSummary
	var samples, failures uint64
	var lastRTT, sampledAt int64
	var rediscoveryDelay=time.Duration(feedbackRediscoveryInterval)
	var s AuxiliaryStatus
	// One timer belongs to the single feedback loop; no per-exchange
	// allocation or extra goroutine for the active/idle poll delay.
	pollTimer:=time.NewTimer(time.Hour)
	pollTimer.Stop()
	defer pollTimer.Stop()
	defer func(){
		if m.ctx.Err() != nil {
			s.State = "off"
			m.publish(s)
		}
	}()
	for generation := 1; m.ctx.Err() == nil; generation++ {
		if m.session != nil && m.session.ctx.Err() != nil {return}
		s = AuxiliaryStatus{State:"connecting", Total:total, EngineGeneration:generation,
			WireQPSLimit:m.profile.EmbeddedWireQPS, PreviousGeneration:previous,
			ProbeSamples:samples, ProbeFailures:failures, ProbeRTTMillis:lastRTT, ProbeSampledAtMS:sampledAt}
		m.publish(s)
		engine, err := md.NewClientContext(m.ctx, m.profile, m.protector)
		if err != nil {
			var discovery *md.ResolverDiscoveryError
			if errors.As(err, &discovery) {
				applyDNSStats(&s, discovery.Snapshot)
			}
			s.FailureReason = "resolver_discovery_failed"
		} else {
			consecutive,good := 0,0
			stableState:="connecting"
			var lastQuality time.Time
			var lastAdmissible bool
			var degradedSince time.Time
			lastPublishedState:="connecting"
			for m.ctx.Err() == nil {
				started := time.Now()
				localPressure:=false
				probeDeadline:=coexistenceProbeTimeout
				if rtt:=engine.AuthenticatedControlRTTMS(); rtt>0 {
					if scaled:=time.Duration(rtt)*time.Millisecond*coexistenceProbeRTTMultiple; scaled>probeDeadline {probeDeadline=scaled}
					if probeDeadline>coexistenceProbeTimeoutCap {probeDeadline=coexistenceProbeTimeoutCap}
				}
				ctx, cancel := context.WithTimeout(m.ctx, probeDeadline)
				if m.session==nil {
					err = engine.Probe(ctx)
				} else {
					if m.session.ctx.Err()!=nil {cancel();engine.Close();return}
					record:=m.session.takeDNSFeedback(int(m.session.feedbackLimit.Load()))
					var reply []byte
					hint:=byte(max(0,min(24,m.session.feedbackLeaseMS.Load()/10)))
					if hint<12 {hint=0}
					reply,err=engine.ExchangeFeedback(ctx,[16]byte(m.session.cipher.id),hint,record)
					if err==nil {
						lease:=feedbackLeaseForRate(engine.WireQPSLimit(),time.Duration(max(1,engine.AuthenticatedControlRTTMS()))*time.Millisecond)
						if lease==0 {m.session.feedbackLeaseMS.Store(-1)} else {m.session.feedbackLeaseMS.Store((lease.Milliseconds()+9)/10*10)}
						m.session.noteDNSFeedback()
						err=m.session.acceptDNSFeedback(reply)
						if errors.Is(err,ErrCapacity) {m.session.feedbackLocalPressure.Add(1);localPressure=true;err=nil}
					}
					if err!=nil {
						m.session.failDNSFeedbackBatch(record)
						kind:=md.FeedbackFailureKind(err)
						// One timed-out exchange is not proof of path-wide failure.
						// Keep the last authenticated freshness fence and original leases.
						if consecutive>=1 || kind!="timeout" && kind!="local_pacing" {
							m.session.feedbackEnabled.Store(false);m.session.feedbackLeaseMS.Store(-1)
						}
					}
				}
				cancel()
				elapsed := time.Since(started)
				// HealthSnapshot scans and allocates for the entire resolver pool.
				// Control delivery uses atomic timing above, never this snapshot.
				refresh:=m.session==nil || lastQuality.IsZero() || time.Since(lastQuality)>=feedbackDiagnosticInterval || err!=nil
				if refresh {next:=engineQuality(engine,total);addDNSRates(&next,s);s=next;lastQuality=time.Now()}
				s.AuthControlRTTMS=engine.AuthenticatedControlRTTMS()
				s.LastExchangeError=""
				// The embedded engine already applies its physical pacing ceiling.
				// Do not irreversibly cut that ceiling in response to transient loss.
				s.EngineGeneration = generation
				s.PreviousGeneration = previous
				if err != nil {
					if consecutive==0 {degradedSince=time.Now()}
					failures++
					consecutive++
					good=0
					if consecutive>=2 {stableState="degraded"}
					s.LastExchangeError=md.FeedbackFailureKind(err)
					if stableState=="degraded" {s.FailureReason="authenticated_probe_failed"}
				} else {
					samples++
					sampledAt=time.Now().UnixMilli()
					rediscoveryDelay=feedbackRediscoveryInterval
					consecutive = 0
					degradedSince = time.Time{}
					lastRTT = max(1, elapsed.Milliseconds())
					s.FailureReason = ""
					if localPressure {s.LastExchangeError="local_receive_capacity"}
					if (s.Healthy >= (total+1)/2 || m.session != nil && s.Healthy > 0) && (s.AuthControlRTTMS==0 || s.AuthControlRTTMS<200) {
						good++
						if good>=2 {stableState="ready"}
					} else {good=0;stableState="degraded"}
				}
				s.State=stableState
				if m.session!=nil {s.FeedbackAdmissible=m.session.dnsFeedbackFresh()}
				s.ProbeSamples, s.ProbeFailures = samples, failures
				s.ProbeRTTMillis, s.ProbeSampledAtMS = lastRTT, sampledAt
				if refresh || s.State!=lastPublishedState || s.FeedbackAdmissible!=lastAdmissible || localPressure {
					m.publish(s);lastPublishedState=s.State;lastAdmissible=s.FeedbackAdmissible
				}
				if consecutive>=3 {
					// A fresh engine starts these counters at zero, so they are
					// generation-relative: nonzero socket or invalid-reply counts,
					// or lost resolver quorum, are genuine death evidence that a
					// rebuild can fix. A non-timeout auth failure (decrypt/auth kind)
					// likewise warrants a fresh handshake. Pure timeouts on a wire
					// that still holds quorum with clean counters are transient:
					// ride them out until the auth channel has been down for the
					// grace window, then concede one rebuild as a last resort.
					kind:=s.LastExchangeError
					transient:=kind==""||kind=="timeout"||kind=="local_pacing"
					wireAlive:=s.SocketErrors==0 && s.InvalidReplies==0 &&
						((m.session==nil && s.Healthy>=(total+1)/2) || (m.session!=nil && s.Healthy>0))
					sustained:=!degradedSince.IsZero() && time.Since(degradedSince)>=authFeedbackGraceWindow
					if sustained || !transient || !wireAlive {break}
				}
				if m.session!=nil && err==nil {
					interval:=150*time.Millisecond
					if m.session.dnsFeedbackActive() && m.session.dnsFeedbackFresh() {interval=10*time.Millisecond}
					if m.session.hasQueuedDNSFeedback() && m.session.dnsFeedbackFresh() {interval=0}
					if !m.pauseFeedback(pollTimer,interval) {break}
				} else if m.session!=nil && consecutive==1 && m.session.dnsFeedbackFresh() {
					// Isolated loss backs off without scheduling a burst or retrying
					// the failed logical records. The physical ceiling is unchanged.
					if !m.pause(250*time.Millisecond) {break}
				} else if m.session!=nil {
					if !m.pause(500*time.Millisecond) {break}
				} else if !m.pause(coexistenceProbeInterval) {break}
			}
			engine.Close()
			if m.session!=nil {
				m.session.feedbackEnabled.Store(false)
				m.session.feedbackLeaseMS.Store(-1)
			}
		}
		if m.ctx.Err() != nil {
			return
		}
		previous = &AuxiliaryGenerationSummary{Generation:generation, FailureReason:s.FailureReason,
			WireAttempts:s.WireAttempts, WireQueries:s.WireQueries, WireReplies:s.WireReplies,
			Timeouts:s.Timeouts, SocketErrors:s.SocketErrors, InvalidReplies:s.InvalidReplies, LastSocketError:s.LastSocketError}
		if !dnsMonitorCanRetry(m.session != nil, generation) {
			s.State = "failed"
			m.publish(s)
			return
		}
		s.State = "connecting"
		m.publish(s)
		if m.session != nil {
			// Do not use the feedback wake channel here: activity must not bypass
			// the rediscovery cooldown while the resolver pool is unavailable.
			timer := time.NewTimer(rediscoveryDelay)
			rediscoveryDelay=min(10*time.Second,2*rediscoveryDelay)
			select {
			case <-m.ctx.Done(): timer.Stop(); return
			case <-m.session.ctx.Done(): timer.Stop(); return
			case <-timer.C:
			}
		} else if !m.pause(10*time.Second) {
			return
		}
	}
}
