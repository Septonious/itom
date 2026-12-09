package mailstream

import (
 "context"
 "errors"
 "testing"
)

func TestRC35RecoveryPublisherPreservesAdmission(t *testing.T) {
 ctx:=context.Background()
 id:=SessionID{1}
 l:=&IMAPLink{ctx:ctx, client:true, attached:id}
 p:=&mailPipe{interactiveTags:make(chan struct{},2)}
 a:=&mailAccountState{link:l,ready:true,id:id,controlWriter:p,
  fast:make(chan mailWork,32),interactive:make(chan mailWork,16)}
 l.accounts=[]*mailAccountState{a}
 a.maintenance.initialMessages=controlMessageLimit+controlRecoveryMessages-1
 a.maintenance.initialOut=uidWatermark{77,5000}
 wire:=header(sealed,id,9)
 a.reclaiming.Store(true)
 if err:=l.SendHousekeeping(ctx,wire);!errors.Is(err,ErrCapacity){t.Fatal("collection exclusion bypassed",err)}
 a.reclaiming.Store(false)
 if err:=l.SendHousekeeping(ctx,wire);err!=nil{t.Fatal(err)}
 var w mailWork
 if rc35RecoveryPublisherEnabled {
  if len(a.fast)!=0||len(a.interactive)!=1{t.Fatal("recovery waited behind DATA actor")}
  w=<-a.interactive
  if w.target!=p{t.Fatal("wrong publisher")}
 } else {
  if len(a.fast)!=1||len(a.interactive)!=0{t.Fatal("default routing changed")}
  w=<-a.fast
 }
 if !w.recovery||!w.control||a.controlQueued!=1||a.queuedBytes!=w.charge{t.Fatal("missing recovery reservation")}
 if err:=l.SendHousekeeping(ctx,wire);!errors.Is(err,ErrCapacity){t.Fatal("recovery reserve bypassed",err)}
}
