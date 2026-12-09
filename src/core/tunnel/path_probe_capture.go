package tunnel

import (
 "encoding/json"

 "itom.local/mailstream"
)

// Optional, bounded qualification evidence from the very same production
// scheduler as Home. No extra network requests; no capture allocations in
// ordinary operation. A full buffer explicitly invalidates the run.
const pathCaptureLimit = 32768
type pathProbeEvidence struct {
 Token uint64
 Account string
 StartedAtUS, CompletedAtUS, RTTUS int64
 Scope byte
 Failure string
}
type pathProbeCapture struct {
 Samples []pathProbeEvidence
 Dropped, SkippedAdaptive, SkippedPinned uint64
}
func (p *pathProbeCapture) add(r mailstream.PathProbeResult) {
 if len(p.Samples)>=pathCaptureLimit {p.Dropped++;return}
 p.Samples=append(p.Samples,pathProbeEvidence{Token:r.Token,Account:r.Account,StartedAtUS:r.Started.UnixMicro(),CompletedAtUS:r.Completed.UnixMicro(),RTTUS:r.RTT.Microseconds(),Scope:r.Scope,Failure:failureCode(r.Err)})
}
func (c *Client) notePathProbeSkip(account string) {
 c.mu.Lock()
 defer c.mu.Unlock()
 if p:=c.pathCapture;p!=nil {
  if account=="" {p.SkippedAdaptive++} else {p.SkippedPinned++}
 }
}
func (c *Client) BeginPathProbeCapture() bool {
 c.mu.Lock()
 defer c.mu.Unlock()
 if c.link==nil || c.pathCapture!=nil {return false}
 c.pathCapture=&pathProbeCapture{Samples:make([]pathProbeEvidence,0,512)}
 return true
}
func (c *Client) EndPathProbeCapture() string {
 c.mu.Lock()
 p:=c.pathCapture
 c.pathCapture=nil
 c.mu.Unlock()
 if p==nil {return "{}"}
 raw,err:=json.Marshal(p)
 if err!=nil {return "{}"}
 return string(raw)
}
