package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"

	md "github.com/Septonious/multidns/core"
)

// DNSProbeMonitor deliberately does not implement Auxiliary. The coexistence
// experiment cannot accidentally publish a logical ITOM record, consume IMAP
// credits, or participate in application delivery feedback.
type DNSProbeMonitor struct {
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

func NewDNSProbeMonitor(parent context.Context, config DNSConfig, uid string, key []byte, protector md.Protector) (*DNSProbeMonitor, error) {
	p, err := config.profile(uid, key)
	if err != nil {
		return nil, err
	}
	// Retain the RC25 aggregate safety ceiling, not a capacity promise.
	p.EmbeddedWireQPS = hybridDNSWireQPS
	ctx, cancel := context.WithCancel(parent)
	m := &DNSProbeMonitor{ctx:ctx, cancel:cancel, profile:p, protector:protector}
	m.status = AuxiliaryStatus{Configured:true, Mode:"coexistence", State:"connecting", Total:len(p.ResolverPool()), WireQPSLimit:p.EmbeddedWireQPS}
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
}

func (m *DNSProbeMonitor) publish(s AuxiliaryStatus) {
	s.Configured = true
	s.Mode = "coexistence"
	// There is no application publication route in this experiment.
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

func (m *DNSProbeMonitor) run() {
	total := len(m.profile.ResolverPool())
	var previous *AuxiliaryGenerationSummary
	var samples, failures uint64
	var lastRTT, sampledAt int64
	var s AuxiliaryStatus
	defer func(){
		if m.ctx.Err() != nil {
			s.State = "off"
			m.publish(s)
		}
	}()
	for generation := 1; generation <= 2 && m.ctx.Err() == nil; generation++ {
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
			consecutive := 0
			for m.ctx.Err() == nil {
				started := time.Now()
				ctx, cancel := context.WithTimeout(m.ctx, coexistenceProbeTimeout)
				err = engine.Probe(ctx)
				cancel()
				elapsed := time.Since(started)
				s = engineQuality(engine,total)
				s.EngineGeneration = generation
				s.PreviousGeneration = previous
				sampledAt = time.Now().UnixMilli()
				if err != nil {
					failures++
					consecutive++
					s.State = "degraded"
					s.FailureReason = "authenticated_probe_failed"
				} else {
					samples++
					consecutive = 0
					lastRTT = max(1, elapsed.Milliseconds())
					s.FailureReason = ""
					if s.Healthy >= (total+1)/2 && lastRTT < 200 {
						s.State = "ready"
					} else {
						s.State = "degraded"
					}
				}
				s.ProbeSamples, s.ProbeFailures = samples, failures
				s.ProbeRTTMillis, s.ProbeSampledAtMS = lastRTT, sampledAt
				m.publish(s)
				if consecutive >= 3 || !m.pause(coexistenceProbeInterval) {
					break
				}
			}
			engine.Close()
		}
		if m.ctx.Err() != nil {
			return
		}
		previous = &AuxiliaryGenerationSummary{Generation:generation, FailureReason:s.FailureReason,
			WireAttempts:s.WireAttempts, WireQueries:s.WireQueries, WireReplies:s.WireReplies,
			Timeouts:s.Timeouts, SocketErrors:s.SocketErrors, InvalidReplies:s.InvalidReplies, LastSocketError:s.LastSocketError}
		if generation == 2 {
			s.State = "failed"
			m.publish(s)
			return
		}
		s.State = "connecting"
		m.publish(s)
		if !m.pause(10*time.Second) {
			return
		}
	}
}
