package mailstream

import "time"

// Faster receipt-clocked discovery is not an increase to the initial flight,
// provider slots, or maximum rate. Limit it to a new, healthy mail epoch,
// observed demand and a fresh fast provider. Unknown, DNS-return, guarded,
// stalled and slow paths retain the original rate clock.
func (c *rc35DeliveryController) fastDiscovery(now time.Time, healthy,inflated bool) bool {
 if !rc35DiscoveryCadenceEnabled || c.draining || inflated || !healthy || !c.demand || c.active!=0 ||
  !rc35Fresh(c.discoveryEpoch,now,3*time.Second) ||
  c.cuts!=c.discoveryEpochCuts ||
  c.healthyAt.IsZero() || now.Sub(c.healthyAt)<200*time.Millisecond {return false}
 if rc35DiscoverySimplexEnabled && c.reverseBulkInEpoch() {return false}
 o:=c.provider
 l:=&c.lanes[0]
 return rc35Fresh(o.at,now,750*time.Millisecond) && o.accounts>=4 &&
  o.command>0 && o.command<=35*time.Millisecond &&
  o.tagged>0 && o.tagged<=100*time.Millisecond &&
  l.controlMean>0 && l.controlMean<=150*time.Millisecond
}

// Any real reverse DATA burst close to, or during, this epoch makes aggressive
// discovery ineligible until the next idle epoch. A direction cannot restart
// acceleration on a temporary gap between inbound envelopes. Control/ACKs
// alone never set the inbound bulk observation.
func (c *rc35DeliveryController) reverseBulkInEpoch() bool {
 if c.discoveryDuplexBlocked {return true}
 if c.reverseBulkAt.IsZero() || c.discoveryEpoch.IsZero() ||
   c.reverseBulkAt.Before(c.discoveryEpoch.Add(-250*time.Millisecond)) {return false}
 c.discoveryDuplexBlocked=true
 c.discoveryDuplexBlocks++
 return true
}
