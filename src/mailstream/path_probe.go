package mailstream

import (
 "bytes"
 "context"
 "encoding/binary"
 "io"
 "net"
 "time"
)

// Reuse the authenticated account probe kinds, with a nonzero scope field.
// No DNS allowlist entry, delivery receipts, retransmission or probe hedges.
// Scope 1 pins both legs to an account; scope 2 uses ordinary mail selection.
const (
 pathPinned uint32 = 1
 pathAdaptive uint32 = 2
 pathProbeTimeout = 2*time.Second
 pathProbeTarget = "rtt.exit.itom.invalid:1"
 pathProbeLimit = 32
)

type PathProbeResult struct {
 Token uint64
 Account string
 RTT time.Duration
 Scope byte
 Started, Completed time.Time
 Err error
}
type pathProbePending struct {
 account string
 started time.Time
}
type pathEchoRequest struct {
 mode uint32
 token uint64
 account string
 received time.Time
}

// A lightweight snapshot of eligible committed accounts, not the full
// storage/transport snapshot. Caller provides fixed capacity.
func (s *Session) PathProbeAccounts(dst []string) []string {
 l,ok:=s.link.(*IMAPLink)
 if !ok {return dst}
 var eligible [20]bool
 if !l.mu.TryLock() {return dst}
 for i,a:=range l.accounts {
  if i>=len(eligible) {break}
  eligible[i]=l.pathProbeEligibleLocked(s.cipher.id,a.config.ID)
 }
 l.mu.Unlock()
 for i,a:=range l.accounts {
  if i>=len(eligible) || !eligible[i] {continue}
  if !a.mu.TryLock(){continue}
  ready:=a.ready && !a.failed && a.id==s.cipher.id && a.controlWriter!=nil && !a.parking.Load() && !a.scaleBlocked.Load() && !a.writerRecovering
  a.mu.Unlock()
  if ready {dst=append(dst,a.config.ID)}
 }
 return dst
}

// Probe requests may not measure the transient union of a make-before-break
// grant change. Ordinary application admission keeps its existing policy.
func (l *IMAPLink) pathProbeEligibleLocked(id SessionID, account string) bool {
 if l.attached!=id || l.grantChanging {return false}
 if l.adaptiveAccounts.Load() && (l.grantSession!=id || !l.stableGrant[account] || l.peerSession!=id) {return false}
 return (l.grantSession!=id || l.grant[account]) && l.peers[account] && !l.remoteUnavailable[account] && (l.remoteActive==nil || l.remoteActive[account])
}

// Pinned diagnostics are opportunistic. They never enter the DATA writer,
// wait for an account lock, or take the last reserved interactive tag.
// This is admission-only: no retry, alternative mailbox or synthetic RTT.
func (l *IMAPLink) tryPinnedPathProbe(ctx context.Context,id SessionID,account string,wire []byte) error {
 if ctx.Err()!=nil {return ctx.Err()}
 if !l.mu.TryLock() {return ErrCapacity}
 if !l.pathProbeEligibleLocked(id,account) {l.mu.Unlock();return ErrCapacity}
 for _,a:=range l.accounts {
  if a.config.ID!=account {continue}
  if !a.mu.TryLock() {l.mu.Unlock();return ErrCapacity}
  p:=a.controlWriter
  charge:=len(wire)*3/2+512
  ready:=a.ready && !a.failed && a.id==id && p!=nil && !a.parking.Load() && !a.scaleBlocked.Load() && !a.writerRecovering && !a.reclaiming.Load()
  if !ready || len(a.interactive)!=0 || len(a.feedbackQueue)!=0 || cap(p.interactiveTags)<2 || len(p.interactiveTags)>=cap(p.interactiveTags)-1 || a.spent+a.queuedBytes+charge>prototypePhysicalBudget || a.controlMessageReservationsLocked()>=controlMessageLimit {
   a.mu.Unlock();l.mu.Unlock();return ErrCapacity
  }
  work:=mailWork{body:bytes.Clone(wire),control:true,charge:charge,target:p,queuedAt:time.Now()}
  select {case a.interactive<-work:
   a.queuedBytes+=charge;a.controlQueued++;a.mu.Unlock();l.mu.Unlock();a.sentPacket(wire);return nil
  default:a.mu.Unlock();l.mu.Unlock();return ErrCapacity}
 }
 l.mu.Unlock();return ErrCapacity
}

// Single scheduler owns submission. Admission is nonblocking, with one
// outstanding pinned request per account and twelve adaptive requests max.
// A saturated probe budget skips a tick instead of adding queue debt.
func (s *Session) StartPathProbe(account string, now time.Time) error {
 l,ok:=s.link.(*IMAPLink)
 if !ok || s.server || s.ctx.Err()!=nil {return ErrClosed}
 if account!="" && (!validIdentity(account)||l.account(account)==nil) {return ErrProtocol}
 if !l.mu.TryLock() {return ErrCapacity}
 changing:=l.grantChanging
 l.mu.Unlock()
 if changing {return ErrCapacity}
 s.mu.Lock()
 adaptive:=0
 for _,p:=range s.pathProbes {
  if account!="" && p.account==account {s.mu.Unlock();return ErrCapacity}
  if p.account=="" {adaptive++}
 }
 if len(s.pathProbes)>=pathProbeLimit || account=="" && adaptive>=12 {s.mu.Unlock();return ErrCapacity}
 s.nextPing++
 token:=s.nextPing
 s.pathProbes[token]=pathProbePending{account,now}
 s.mu.Unlock()
 mode:=pathPinned
 if account=="" {mode=pathAdaptive}
 body,e:=(frame{kind:frameAccountPing,stream:mode,offset:token,data:[]byte(account)}).encode()
 if e==nil {
  var wire []byte
  wire,_,e=s.cipher.seal(body)
  if e==nil {
   if account=="" {e=l.Send(s.ctx,wire,true)} else {e=l.tryPinnedPathProbe(s.ctx,s.cipher.id,account,wire)}
  }
 }
 if e!=nil {
  s.mu.Lock();delete(s.pathProbes,token);s.mu.Unlock()
 }
 return e
}

func (s *Session) PathProbeResults() <-chan PathProbeResult {return s.pathResults}

func (s *Session) ExpirePathProbes(now time.Time) {
 s.mu.Lock()
 defer s.mu.Unlock()
 for token,p:=range s.pathProbes {
  if now.Sub(p.started)>=pathProbeTimeout {
   delete(s.pathProbes,token)
   select {case s.pathResults<-PathProbeResult{Token:token,Account:p.account,Started:p.started,Completed:now,Err:context.DeadlineExceeded}:default:}
  }
 }
}

func (s *Session) handlePathProbe(f frame,seq uint64) {
 l,ok:=s.link.(*IMAPLink)
 if !ok || f.offset==0 || (f.stream!=pathPinned && f.stream!=pathAdaptive) {return}
 l.mu.Lock()
 received:=l.receivedRoutes[receivedRoute{s.cipher.id,seq}]
 l.mu.Unlock()
 if received=="" {return} // not an authenticated physical mail route
 if s.seenValid[seq%replaySlots] && s.seen[seq%replaySlots]==seq {return}
 s.seen[seq%replaySlots],s.seenValid[seq%replaySlots]=seq,true
 if s.server && f.kind==frameAccountPing {
  account:=string(f.data)
  if f.stream==pathPinned && (account!=received || !validIdentity(account)) || f.stream==pathAdaptive && account!="" {return}
  select {case s.pathEcho<-pathEchoRequest{f.stream,f.offset,account,time.Now()}:default:}
  return
 }
 if s.server || f.kind!=frameAccountPong || len(f.data)<1 || f.data[0]<1 || f.data[0]>2 {return}
 account:=string(f.data[1:])
 if f.stream==pathPinned && (account!=received || !validIdentity(account)) || f.stream==pathAdaptive && account!="" {return}
 now:=time.Now()
 s.mu.Lock()
 p,ok:=s.pathProbes[f.offset]
 if ok && p.account==account && ((account=="")== (f.stream==pathAdaptive)) {
  delete(s.pathProbes,f.offset)
  if account != "" && now.After(p.started) && now.Sub(p.started) < pathProbeTimeout {
   if a := l.account(account); a != nil {
    a.round.Store(&verifiedRound{id: s.cipher.id, at: now, elapsed: now.Sub(p.started)})
   }
  }
  if now.Sub(p.started)<pathProbeTimeout {
   select {case s.pathResults<-PathProbeResult{Token:f.offset,Account:account,RTT:now.Sub(p.started),Scope:f.data[0],Started:p.started,Completed:now}:default:}
  } else {
   select {case s.pathResults<-PathProbeResult{Token:f.offset,Account:account,Started:p.started,Completed:now,Err:context.DeadlineExceeded}:default:}
  }
 }
 s.mu.Unlock()
}

// One reusable authenticated relay stream per RU session, pipelined with a
// bounded FIFO. The exit knows only the fixed 16-byte challenge; it never
// receives mail configuration. A broken generation discards outstanding
// measurements rather than retransmitting or blocking the session reader.
func (s *Session) pathEchoLoop() {
 for {
  var first pathEchoRequest
  select {case <-s.ctx.Done():return;case first=<-s.pathEcho:}
  if time.Since(first.received)>=pathProbeTimeout {continue}
  life,cancel:=context.WithTimeout(s.ctx,60*time.Second)
  setup:=time.AfterFunc(4*time.Second,cancel)
  conn,e:=s.dial(life,"tcp",pathProbeTarget)
  if !setup.Stop() || e!=nil || conn==nil {
   if conn!=nil {conn.Close()}
   cancel()
   // Do not repeatedly negotiate an unavailable exit at probe rate.
   timer:=time.NewTimer(500*time.Millisecond)
   select {case <-s.ctx.Done():timer.Stop();return;case <-timer.C:}
   continue
  }
  s.pathEchoGeneration(life,cancel,conn,first)
  cancel()
 }
}
func (s *Session) pathEchoGeneration(ctx context.Context,cancel context.CancelFunc,conn net.Conn,first pathEchoRequest) {
 defer conn.Close()
 stop:=context.AfterFunc(ctx,func(){conn.Close()})
 defer stop()
 pending:=make(chan pathEchoRequest,pathProbeLimit)
 done:=make(chan struct{})
 // Stop admission before the hard lifetime. A planned rotation drains
 // issued challenges under their original deadline. Failures still cancel.
 deadline,_:=ctx.Deadline()
 rotate:=time.NewTimer(time.Until(deadline)-pathProbeTimeout-time.Second)
 defer rotate.Stop()
 go func(){
  defer close(done)
  defer close(pending)
  if err:=writePathChallenges(ctx,conn,first,s.pathEcho,pending,rotate.C);err!=nil {cancel()}
 }()
 defer func(){cancel();conn.Close();<-done}()
 l:=s.link.(*IMAPLink)
 var reply [17]byte
 for {
  select {
  case <-ctx.Done():return
  case request,ok:=<-pending:
   if !ok {return}
   _=conn.SetReadDeadline(time.Now().Add(pathProbeTimeout))
   if _,e:=io.ReadFull(conn,reply[:]);e!=nil || reply[0]<1 || reply[0]>2 || binary.BigEndian.Uint64(reply[1:9])!=request.token || binary.BigEndian.Uint64(reply[9:])!=uint64(request.mode) {return}
   if time.Since(request.received)>=pathProbeTimeout {continue}
   data:=append([]byte{reply[0]},request.account...)
   plain,e:=(frame{kind:frameAccountPong,stream:request.mode,offset:request.token,data:data}).encode()
   if e!=nil {continue}
   wire,_,e:=s.cipher.seal(plain)
   if e!=nil {continue}
   if request.mode==pathPinned {_=l.sendOnAccount(ctx,s.cipher.id,request.account,wire,controlMessageLimit)} else {_=l.Send(ctx,wire,true)}
  }
 }
}
