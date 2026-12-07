package tunnel

import (
	"context"
	"strings"
	"time"

	"itom.local/core/accountpolicy"
	mailstream "itom.local/mailstream"
)

// A bearer change invalidates observations; it does not prescribe capacity.
func (c *Client) SetNetworkType(kind string) {
	c.mu.Lock()
	c.networkType = strings.ToLower(kind)
	c.mu.Unlock()
}

func (c *Client) accountController(ctx context.Context) {
	defer c.workers.Done()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var observer capacityObserver
	var lastKind string
	var epoch uint32 = 1
	var lastReport time.Time
	var previous accountpolicy.Observation
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			c.mu.Lock()
			kind := c.networkType
			probe := c.probe
			c.mu.Unlock()
			if kind != lastKind {
				observer = capacityObserver{}
				lastKind = kind
				epoch++
				lastReport = time.Time{}
			}
			mail := c.link.Snapshot()
			session := c.session.Snapshot()
			if !mail.GrantNegotiated {
				continue
			}
			obs := observer.observe(now, mail, session, probe.RTTMillis, probe.SampledAtMS)
			if probe.Failure != "" {
				obs.Healthy = false
				obs.Fresh = false
				obs.Severe = true
			}
			// A report every two seconds at most while quiet, with immediate state
			// transitions. No client-side account parking or speculative grant.
			changed := obs.Demand != previous.Demand || obs.Healthy != previous.Healthy || obs.Congested != previous.Congested || obs.Fresh != previous.Fresh || obs.Ready != previous.Ready || obs.Severe != previous.Severe
			if !obs.Demand && !changed && !lastReport.IsZero() && now.Sub(lastReport) < 2*time.Second {
				continue
			}
			if c.session.ReportCapacity(mailstream.CapacityReport{Demand: obs.Demand, Progress: obs.Progress, Healthy: obs.Healthy, Congested: obs.Congested, Fresh: obs.Fresh, Quiet: obs.Quiet, Ready: obs.Ready, Rate: obs.Rate, Queue: obs.Queue, Epoch: epoch, Severe: obs.Severe, BaselineSamples: obs.BaselineSamples, QualityAtMS: obs.QualityAtMS, AppRTT: obs.AppRTT, CommandP95: obs.CommandP95, PublicationP95: obs.PublicationP95, ExcessMS: obs.ExcessMS}) == nil {
				lastReport = now
				previous = obs
			}
		}
	}
}
