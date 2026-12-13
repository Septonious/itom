package tunnel

import (
 "context"
 "slices"
 "time"

 "itom.local/mailstream"
)

const mainProbeTick=250*time.Millisecond
const accountGroupTick=250*time.Millisecond
const accountWindow=3*time.Second

type accountRTTValue struct {
 at time.Time
 ms int64
}
type accountRTTHistory struct {
 values [16]accountRTTValue
 next int
 latestToken uint64
 latestAt time.Time
 latestMS int64
 failures uint64
}
type AccountPathRTT struct {
 MinMS, MedianMS, P95MS, P99MS, LatestMS, MaxMS int64
 Samples int
 Failures uint64
 LatestAtMS int64
}
func (h *accountRTTHistory) record(r mailstream.PathProbeResult) {
 ms:=int64(0)
 if r.Err==nil && r.RTT>0 {
  ms=max(1,r.RTT.Milliseconds())
  h.values[h.next]=accountRTTValue{r.Completed,ms}
  h.next=(h.next+1)%len(h.values)
 } else {h.failures++}
 if r.Token>=h.latestToken {
  h.latestToken=r.Token;h.latestAt=r.Completed;h.latestMS=ms
 }
}
func (h *accountRTTHistory) snapshot(now time.Time) AccountPathRTT {
 r:=AccountPathRTT{Failures:h.failures}
 var samples [len(h.values)]int64
 for _,v:=range h.values {
  if v.ms<=0 || now.Sub(v.at)<0 || now.Sub(v.at)>accountWindow {continue}
  samples[r.Samples]=v.ms
  r.Samples++
 }
 // Nearest rank over the same bounded success window. A timeout is
 // recorded as a failure and can never supply an artificial zero RTT.
 if n:=r.Samples; n>0 {
  slices.Sort(samples[:n])
  r.MinMS,r.MaxMS=samples[0],samples[n-1]
  r.MedianMS=samples[(n-1)/2]
  r.P95MS=samples[(95*n-1)/100]
  r.P99MS=samples[(99*n-1)/100]
 }
 if !h.latestAt.IsZero() && now.Sub(h.latestAt)>=0 && now.Sub(h.latestAt)<=accountWindow {
  r.LatestMS=h.latestMS;r.LatestAtMS=h.latestAt.UnixMilli()
 }
 return r
}

// Deterministic rotating groups, including the final partial group. The
// active list can change without retaining an obsolete account index.
func nextProbeGroup(accounts []string,last string) []string {
 if len(accounts)==0 {return nil}
 start:=0
 for start<len(accounts) && accounts[start]<=last {start++}
 if start==len(accounts) {start=0}
 return accounts[start:min(len(accounts),start+max(1,(len(accounts)+4)/5))]
}

func (c *Client) runMailPathProbes(ctx context.Context) {
 fast:=time.NewTicker(mainProbeTick)
 defer fast.Stop()
 last:=""
 var storage [20]string
 results:=c.session.PathProbeResults()
 // Results are consumed independently of the scheduling clocks.
 for {
  select {
  case <-ctx.Done():return
  case <-c.session.Done():return
  case r:=<-results:
   c.recordPathRTT(r)
  case <-fast.C:
   now:=time.Now()
   c.session.ExpirePathProbes(now)
   if err:=c.session.StartPathProbe("",now);err!=nil {c.notePathProbeSkip("")}
   active:=c.session.PathProbeAccounts(storage[:0])
   slices.Sort(active)
   selected:=nextProbeGroup(active,last)
   if len(selected)>0 {last=selected[len(selected)-1]}
   for _,account:=range selected {
    // At most one outstanding pinned probe per account; skip rather than
    // building a queue on a mailbox that is already slow.
    if err:=c.session.StartPathProbe(account,now);err!=nil {c.notePathProbeSkip(account)}
   }
  }
 }
}
func (c *Client) recordPathRTT(r mailstream.PathProbeResult) {
 c.mu.Lock()
 if capture:=c.pathCapture;capture!=nil {capture.add(r)}
 if r.Account=="" {
  c.echo.record(r)
  p:=&c.exitProbe
  if r.Err!=nil {p.Failures++} else {p.Samples++}
  if r.Token>=c.latestPathToken {
   c.latestPathToken=r.Token
   p.SampledAtMS=r.Completed.UnixMilli()
   if r.Err!=nil {p.Failure=failureCode(r.Err);p.RTTMillis=0} else {
    p.Failure="";p.RTTMillis=max(1,r.RTT.Milliseconds())
    if r.Scope==1 {p.Route="direct"} else {p.Route="exit"}
   }
  }
 } else {
  if c.accountPathRTT==nil {c.accountPathRTT=make(map[string]*accountRTTHistory,20)}
  h:=c.accountPathRTT[r.Account]
  if h==nil {h=&accountRTTHistory{};c.accountPathRTT[r.Account]=h}
  h.record(r)
 }
 c.mu.Unlock()
 if c.traceProbes && c.trace!=nil {
  scope:="mail_adaptive_exit_echo";event:="client_exit_probe"
  if r.Account!="" {scope="mail_same_account_exit_echo";event="client_account_probe"}
  _=c.trace.record(map[string]any{"Event":event,"Revision":TransportRevision,"ProbeScope":scope,"Account":r.Account,"StartedAtUS":r.Started.UnixMicro(),"SampledAtMS":r.Completed.UnixMilli(),"RTTUS":r.RTT.Microseconds(),"Failure":failureCode(r.Err),"Scope":r.Scope})
 }
}
