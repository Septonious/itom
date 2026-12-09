package mailstream

import (
 "context"
 "io"
 "net"
 "testing"
 "time"
)

// Test-only counterpart of the production relay's fixed 16-byte challenge
// and 17-byte scoped reply. The surrounding IMAP path is not substituted.
func fixturePathEcho(ctx context.Context,scope byte) net.Conn {
 local,peer:=net.Pipe()
 go func(){
  defer peer.Close()
  stop:=context.AfterFunc(ctx,func(){peer.Close()});defer stop()
  var b [17]byte
  b[0]=scope
  for {
   if _,err:=io.ReadFull(peer,b[1:]);err!=nil {return}
   if _,err:=peer.Write(b[:]);err!=nil {return}
  }
 }()
 return local
}
func fixtureMailPathRTT(t *testing.T,ctx context.Context,s *Session,account string) time.Duration {
 t.Helper()
 probe,stop:=context.WithTimeout(ctx,2500*time.Millisecond)
 defer stop()
 start:=time.Now()
 for {
  err:=s.StartPathProbe(account,start)
  if err==nil {break}
  if err!=ErrCapacity {t.Fatal("path probe admission",err)}
  select {case <-probe.Done():t.Fatal("no path admission",probe.Err());case <-time.After(25*time.Millisecond):start=time.Now()}
 }
 ticker:=time.NewTicker(50*time.Millisecond)
 defer ticker.Stop()
 for {
  select {
  case <-probe.Done():t.Fatal("mail-to-exit RTT missing",probe.Err())
  case <-ticker.C:s.ExpirePathProbes(time.Now())
  case r:=<-s.PathProbeResults():
   if r.Account!=account || r.Scope!=1 || r.Err!=nil || r.RTT<=0 || r.RTT>pathProbeTimeout {t.Fatalf("invalid production path RTT: %+v",r)}
   if r.Started.Before(start) {t.Fatalf("stale path probe: %+v",r)}
   return r.RTT
  }
 }
}
func TestRC34PathProbeRejectsWrongPhysicalAccount(t *testing.T) {
 id:=SessionID{1}
 l:=&IMAPLink{receivedRoutes:map[receivedRoute]string{{id,12}:"second",{id,13}:"first"}}
 s:=&Session{link:l,cipher:&cipherPair{id:id},pathProbes:map[uint64]pathProbePending{7:{"first",time.Now()}},pathResults:make(chan PathProbeResult,1)}
 f:=frame{kind:frameAccountPong,stream:pathPinned,offset:7,data:append([]byte{1},[]byte("first")...)}
 s.handlePathProbe(f,12)
 if len(s.pathProbes)!=1 || len(s.pathResults)!=0 {t.Fatal("cross-account response accepted")}
 s.handlePathProbe(f,13)
 r:=<-s.pathResults
 if r.Account!="first" || r.Scope!=1 || r.RTT<=0 || r.Err!=nil {t.Fatal(r)}
 s.handlePathProbe(f,13)
 if len(s.pathResults)!=0 {t.Fatal("duplicate response accepted")}
}
func TestRC34PathProbeNeverDNSFeedback(t *testing.T) {
 for _,kind:=range []byte{frameAccountPing,frameAccountPong} {
  for _,mode:=range []uint32{pathPinned,pathAdaptive} {
   f:=frame{kind:kind,stream:mode,offset:1}
   if validDNSFeedback(f) {t.Fatal("mail-path probe admitted to DNS")}
  }
 }
}
