package mailstream

import "time"

// Experimental receipt-clocked controller. All fields are owned by Session.mu.
// It does not change application credit, physical publication admission,
// authentication, retransmission, mailbox bounds or the negotiated grant.
const rc35RateMaximum = 32_000_000.0

type rc35ReceiptLane struct {
 controlBase,controlMean,bulkBase,bulkMean,fullBase time.Duration
 controlAt,bulkAt time.Time
 rounds [128]int
 roundBytes int
}

func rc35Mean(old, sample time.Duration) time.Duration {
 if old==0 {return sample}
 return (7*old+sample)/8
}

func (l *rc35ReceiptLane) control(sample time.Duration, now time.Time) {
 if sample<=0 {return}
 if l.controlBase==0 || sample<l.controlBase {l.controlBase=sample}
 l.controlMean=rc35Mean(l.controlMean,sample)
 l.controlAt=now
}

func (l *rc35ReceiptLane) bulk(n int, sample time.Duration, full bool, now time.Time) {
 if sample<=0 {return}
 if l.bulkBase==0 || sample<l.bulkBase {l.bulkBase=sample}
 l.bulkMean=rc35Mean(l.bulkMean,sample)
 l.bulkAt=now
 if !full {return}
 bucket:=min(len(l.rounds)-1,int(sample/(25*time.Millisecond)))
 l.rounds[bucket]+=n
 l.roundBytes+=n
 if l.roundBytes<initialDeliveryWindow {return}
 left:=(l.roundBytes+1)/2
 for i,n:=range l.rounds {
  left-=n
  if left<=0 {
   round:=time.Duration(i+1)*25*time.Millisecond
   if l.fullBase==0 || round<l.fullBase {l.fullBase=round}
   break
  }
 }
 clear(l.rounds[:])
 l.roundBytes=0
}

func (l *rc35ReceiptLane) baseline() time.Duration {return max(l.bulkBase,l.fullBase)}

func rc35Fresh(at, now time.Time, budget time.Duration) bool {
 return !at.IsZero() && !now.Before(at) && now.Sub(at)<=budget
}

func (l *rc35ReceiptLane) evidence(now time.Time) (healthy,inflated bool) {
 base:=l.baseline()
 if base==0 || l.controlBase==0 ||
  !rc35Fresh(l.controlAt,now,750*time.Millisecond) ||
  !rc35Fresh(l.bulkAt,now,max(750*time.Millisecond,2*base)) {return false,false}
 controlHigh:=l.controlMean>l.controlBase+max(50*time.Millisecond,l.controlBase/2)
 bulkHigh:=l.bulkMean>base+max(80*time.Millisecond,base/3)
 return !controlHigh&&!bulkHigh,controlHigh&&bulkHigh
}

type rc35DeliveryController struct {
 lanes [2]rc35ReceiptLane // return route of an independently timed receipt: mail or DNS
 active int
 window int
 rate,pace float64 // acknowledged carrier bytes/s, and separately selected pacing budget
 start,progress,step,evidenceAt,healthyAt time.Time
 acked int
 rateBound float64
 demand bool
 pacingLimited bool // real dispatcher deferral, distinct from flight limitation
 valid bool
 draining bool
 cuts,raises uint64
 provider rc35ProviderObservation
 providerTailReceipts uint64
 startupHintUnconfirmed bool
 startupHints uint64
 fastStartupUntil time.Time
 fastStartupHints uint64
 discoveryEpoch time.Time
 discoveryFastSteps uint64
 discoveryEpochCuts uint64
 reverseBulkAt time.Time
 discoveryDuplexBlocked bool
 discoveryDuplexBlocks uint64
}

func rc35Lane(dns bool) int {if dns {return 1}; return 0}

func (c *rc35DeliveryController) begin(now time.Time) {
 for i:=range c.lanes {
  l:=&c.lanes[i]
  c.lanes[i]=rc35ReceiptLane{controlBase:l.controlBase,controlMean:l.controlMean,controlAt:l.controlAt}
 }
 c.active=0
 c.window=c.initialWindow(now)
 c.fastStartupUntil=time.Time{}
 if c.fastStartupEvidence(now) {
  c.fastStartupUntil=now.Add(time.Second)
  c.fastStartupHints++
 }
 c.startupHintUnconfirmed=c.window>initialDeliveryWindow
 if c.startupHintUnconfirmed {c.startupHints++}
 c.rate,c.pace=0,0
 c.start,c.progress=now,now
 c.discoveryEpoch=now
 c.discoveryEpochCuts=c.cuts
 c.discoveryDuplexBlocked=false
 c.step,c.evidenceAt,c.healthyAt=time.Time{},time.Time{},time.Time{}
 c.acked,c.rateBound=0,0
 c.demand,c.pacingLimited,c.valid,c.draining=false,false,false,false
}

func (c *rc35DeliveryController) stalled(now time.Time, flight int) bool {
 return flight>0 && !c.progress.IsZero() &&
  now.Sub(c.progress)>max(time.Second,4*c.lanes[c.active].baseline())
}
func (c *rc35DeliveryController) allowance(now time.Time, flight int) int {
 if c.stalled(now,flight) {return initialDeliveryWindow}
 if c.startupHintUnconfirmed && c.providerCap(now)==0 && !c.fastStartupEvidence(now) {return initialDeliveryWindow}
 if c.fastStartupActive(now) {return max(initialDeliveryWindow,min(4<<20,c.window))}
 if cap:=c.providerCap(now);cap>0 {return max(initialDeliveryWindow,min(cap,c.window))}
 return max(initialDeliveryWindow,min(maxPendingBytes,c.window))
}
func (c *rc35DeliveryController) pacing(now time.Time, flight int) float64 {
 if c.stalled(now,flight) {return min(c.pace,1_000_000)}
 if c.providerCap(now)>0 && !c.draining {return 0}
 if c.fastStartupActive(now) {return 0}
 // A small receipt-limited first flight cannot measure sustained writer
 // capacity. Avoid metering individual partial envelopes during discovery.
 // The independently bounded flight remains in force, including on mobile.
 if !c.draining && c.rate*c.lanes[c.active].baseline().Seconds() < 2*maxBulkMailPlain && c.pace < 2_500_000 {return 0}
 return c.pace
}

func (c *rc35DeliveryController) observeControl(sample time.Duration, now time.Time, dns,sentDNS bool) {
 // DNS-first forward control is not a measurement of the IMAP writer.
 if !sentDNS {c.lanes[rc35Lane(dns)].control(sample,now)}
}

func (c *rc35DeliveryController) receipt(n int, sample time.Duration, now time.Time, dns bool, full,limited bool, bound float64) {
 if c.start.IsZero() {c.begin(now)}
 c.progress=now
 c.acked+=n
 c.demand=c.demand||limited
 c.rateBound=max(c.rateBound,bound)
 if sample>0 {
  c.startupHintUnconfirmed=false
  lane:=rc35Lane(dns)
  if c.active!=lane {
   // A route change is not queue inflation. Require fresh paired evidence.
   c.evidenceAt,c.healthyAt=time.Time{},time.Time{}
   c.active=lane
  }
  c.lanes[lane].bulk(n,sample,full,now)
  c.valid=true
 }
 l:=&c.lanes[c.active]
 healthy,inflated:=l.evidence(now)
 providerCap:=c.providerCap(now)
 if providerCap>0 {
  c.providerTailReceipts++
  // Writer occupancy can inflate receipt latency without a congested link.
  // Keep the hard paired guard for large independent receipt excursions.
  if inflated && l.controlMean<=max(350*time.Millisecond,l.controlBase+c.provider.tagged) && l.bulkMean<=l.baseline()+2*c.provider.tagged {inflated=false}
 }
 if inflated {
  if c.evidenceAt.IsZero() {c.evidenceAt=now}
 } else {c.evidenceAt=time.Time{}}
 if healthy {
  if c.healthyAt.IsZero() {c.healthyAt=now}
 } else {c.healthyAt=time.Time{}}

 // The window and pacing budget are different actuators. In particular,
 // the first paced sample is not a capacity limit. Grow the window on the
 // receipt clock when the dispatcher actually ran out of flight allowance.
 // With missing or conflicting latency evidence, keep exploration bounded
 // by a measured round and one extra publication, not an arbitrary speed.
 base:=l.baseline()
 if limited && sample>0 && !inflated && !c.draining {
  ceiling:=maxPendingBytes
  if c.rate==0 {
   ceiling=max(2*initialDeliveryWindow,4*maxBulkMailPlain)
  } else if !healthy {
   horizon:=min(maxBulkDeliveryHorizon,max(500*time.Millisecond,2*base+200*time.Millisecond))
   ceiling=max(initialDeliveryWindow,min(maxPendingBytes,int(max(c.rate,c.pace)*horizon.Seconds())+maxBulkMailPlain))
  }
  if providerCap>0 {ceiling=providerCap}
  if c.window<ceiling {c.window=min(ceiling,c.window+n)}
 }
 fastDiscovery:=c.fastDiscovery(now,healthy,inflated)
 interval,stepInterval:=250*time.Millisecond,500*time.Millisecond
 if fastDiscovery {interval,stepInterval=125*time.Millisecond,250*time.Millisecond}
 elapsed:=now.Sub(c.start)
 if elapsed<interval {return}
 observed:=float64(c.acked)/elapsed.Seconds()
 if c.rateBound>0 {observed=min(observed,c.rateBound)}
 observed=min(rc35RateMaximum,observed)
 canStep:=c.step.IsZero()||now.Sub(c.step)>=stepInterval
 if c.valid && c.rateBound>0 && observed>0 {
  if c.rate==0 {c.rate=observed;c.pace=max(c.pace,observed)}
  // Sparse samples and the controller's own limiter do not prove loss.
  c.rate=max(c.rate,observed)
  if canStep && !c.evidenceAt.IsZero() && now.Sub(c.evidenceAt)>=200*time.Millisecond {
   // Reduce the selected budget, not the already throttled observed rate.
   // Otherwise every congested round compounds the previous reduction.
   c.pace=max(500_000,c.pace*.8)
   c.draining=true
   c.cuts++
   c.step=now
  } else if !inflated && c.demand {
   // Unknown evidence is not healthy evidence. It permits a slower,
   // strictly receipt-funded probe after a bounded drain, not a cut.
   if c.draining && !c.step.IsZero() && now.Sub(c.step)>=time.Second {
    c.draining=false
   }
   if !c.draining {
    c.pace=max(c.pace,observed)
    // A genuinely pacing-limited sender may measure less than its own
    // budget (batch granularity, sparse receipts, tagged APPEND service).
    // Permit a bounded probe even then. Never grow the budget indefinitely
    // beyond demonstrated delivery; a carrier-limited sender must instead
    // make progress through its independently receipt-clocked window.
    gain:=1.15
    ready:=observed>=c.pace*.8||c.pacingLimited
    if healthy && !c.healthyAt.IsZero() && now.Sub(c.healthyAt)>=200*time.Millisecond {gain=1.30}
    if fastDiscovery {gain=1.45}
    if canStep && ready {
     next:=min(rc35RateMaximum,2*c.rate,c.pace*gain)
     if next>c.pace {
      c.pace=next
      c.raises++
      if fastDiscovery {c.discoveryFastSteps++}
      c.step=now
     }
    }
   }
  } else if !c.draining && c.pace<observed && !inflated {
   c.pace=observed
  }
 }
 if c.pace>0 && base>0 {
  horizon:=min(maxBulkDeliveryHorizon,base+50*time.Millisecond)
  target:=max(initialDeliveryWindow,min(maxPendingBytes,int(c.pace*horizon.Seconds())))
  if providerCap>0 && !c.draining && !inflated {
   // A slow tagged slot is not a measured network rate. Preserve the
   // receipt-funded flight while the bounded physical writer queues work.
   c.window=min(c.window,providerCap)
  } else if c.draining || inflated {
   c.window=min(c.window,target)
  } else if c.demand && c.valid && target>c.window {
   // Target-based growth is still bounded by real acknowledged bytes.
   c.window=min(target,c.window+c.acked)
  }
 }
 c.start,c.acked,c.rateBound=now,0,0
 c.demand,c.pacingLimited,c.valid=false,false,false
}

// Adapter preserves delivery/abandon accounting and compression-resistant
// marks. No other transport or session state is changed by the experiment.
func (w *deliveryWindow) rc35Sent(n int,now time.Time,bulk bool) deliveryMark {
 w.flight+=n
 if !bulk {return deliveryMark{}}
 if w.bulkFlight==0 {
  w.firstSent=now
  if w.needsBulkEpoch(now) {
   w.rc35.begin(now)
   w.bulkEpochResets++
   w.limited=false
  }
 }
 w.bulkFlight+=n
 at:=maxTimeStamp(w.deliveredAt,w.firstSent)
 return deliveryMark{w.totalDelivered,at,w.firstSent,now}
}

func (w *deliveryWindow) observeReceiptControl(sample time.Duration, now time.Time, dns,sentDNS bool) {
 if w.rc35==nil {w.observeInteractive(sample,now);return}
 w.rc35.observeControl(sample,now,dns,sentDNS)
 w.rc35Project(now)
}

func (w *deliveryWindow) deliveredReceipt(n int,sample time.Duration,now time.Time,bulk bool,m deliveryMark,dns,sentDNS bool) {
 if w.rc35==nil {w.delivered(n,sample,now,bulk,m);return}
 w.flight-=n
 if !bulk {w.observeReceiptControl(sample,now,dns,sentDNS);return}
 full:=w.limited&&w.bulkFlight>=initialDeliveryWindow/2
 w.bulkFlight=max(0,w.bulkFlight-n)
 w.totalDelivered+=uint64(n)
 bound:=0.0
 if !m.sent.IsZero() {
  interval:=max(m.sent.Sub(m.firstSent),now.Sub(m.deliveredAt))
  if interval>0 && w.totalDelivered>=m.delivered {bound=float64(w.totalDelivered-m.delivered)/interval.Seconds()}
  w.firstSent=maxTimeStamp(w.firstSent,m.sent)
 }
 w.deliveredAt,w.last=now,now
 previous:=w.rc35.start
 w.rc35.receipt(n,sample,now,dns,full,w.limited,bound)
 if w.rc35.start.After(previous) {w.limited=false}
 w.rc35Project(now)
}

// Project the selected lane and actual controller decisions into existing
// diagnostics. Legacy guard/cap functions are not the decision makers here.
func (w *deliveryWindow) rc35Project(now time.Time) {
 c:=w.rc35
 l:=&c.lanes[c.active]
 w.base,w.bulkRTT,w.saturatedBase,w.bulkSampleAt=l.bulkBase,l.bulkMean,l.fullBase,l.bulkAt
 w.controlBase,w.controlRTT,w.controlAt=l.controlBase,l.controlMean,l.controlAt
 w.rate,w.limit=c.rate,c.window
 w.horizon=min(maxBulkDeliveryHorizon,l.baseline()+50*time.Millisecond)
 w.queueEvidenceAt=c.evidenceAt
 if c.draining {w.queueGuardUntil=now.Add(500*time.Millisecond)} else {w.queueGuardUntil=time.Time{}}
 w.relativeGuardActivations=c.cuts
 w.pacer.guarded=c.draining
}
