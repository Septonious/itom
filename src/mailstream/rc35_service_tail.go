package mailstream

import (
 "sort"
 "time"
)

// Local paired service observations. These do not measure visibility or prove
// congestion absence; this is an opt-in bounded writer-occupancy ablation.
type rc35ProviderObservation struct {
 at time.Time
 tagged,command time.Duration
 accounts int
}

func (o rc35ProviderObservation) tail(now time.Time) bool {
 return rc35Fresh(o.at,now,750*time.Millisecond) && o.accounts>=3 &&
  o.command>0 && o.command<=35*time.Millisecond &&
  o.tagged>=120*time.Millisecond && o.tagged-o.command>=90*time.Millisecond
}

func (c *rc35DeliveryController) providerCap(now time.Time) int {
 if !rc35ServiceTailEnabled || !c.provider.tail(now) {return 0}
 return min(maxPendingBytes,2*c.provider.accounts*maxBulkMailPlain)
}

// Snapshot only the stable authenticated grant. Never wait on account locks
// from the session ACK path. Read both services from the same ready account.
func (l *IMAPLink) rc35ProviderSample(id SessionID,now time.Time) rc35ProviderObservation {
 o:=rc35ProviderObservation{at:now}
 var eligible [20]bool
 if !l.mu.TryLock(){return o}
 for i,a:=range l.accounts {
  if i>=len(eligible){break}
  eligible[i]=l.pathProbeEligibleLocked(id,a.config.ID)
 }
 l.mu.Unlock()
 var tagged,command []time.Duration
 for i,a:=range l.accounts {
  if i>=len(eligible)||!eligible[i]||!a.mu.TryLock(){continue}
  if a.ready&&!a.failed&&a.id==id&&a.control!=nil&&a.controlWriter!=nil&&a.writer!=nil&&!a.parking.Load()&&!a.scaleBlocked.Load()&&!a.writerRecovering {
   t,cmd:=time.Duration(a.controlServiceMean.Load()),time.Duration(a.control.latency.Load())
   ta,ca:=a.controlServiceAt.Load(),a.control.latencyAt.Load()
   if t>0&&cmd>0&&ta>0&&ca>0&&rc35Fresh(time.Unix(0,ta),now,3*time.Second)&&rc35Fresh(time.Unix(0,ca),now,2*time.Second){
    tagged=append(tagged,t)
    command=append(command,cmd)
   }
  }
  a.mu.Unlock()
 }
 o.accounts=len(tagged)
 if o.accounts>=3 {
  sort.Slice(tagged,func(i,j int)bool{return tagged[i]<tagged[j]})
  sort.Slice(command,func(i,j int)bool{return command[i]<command[j]})
  o.tagged,o.command=tagged[len(tagged)/2],command[len(command)/2]
 }
 return o
}
