package mailstream

import "time"

// No new tag, wait, or unadmitted feedback. Join only a compatible prefix
// already held by the sole publisher. Limit extra urgent serialization to 8 KiB.
func rc35PiggybackAccepted(urgent,pending []mailWork)([]mailWork,[]mailWork) {
 if len(urgent)==0||len(urgent)>=16||len(pending)==0{return urgent,pending}
 first:=urgent[0]
 _,id,_,err:=parseHeader(first.body)
 if err!=nil||first.target==nil{return urgent,pending}
 used:=6
 for _,w:=range urgent {used+=4+len(w.body)}
 added,extra:=0,0
 for _,w:=range pending {
  if len(urgent)+added>=16||!w.feedback||w.recovery||w.target!=first.target{break}
  _,nextID,_,e:=parseHeader(w.body)
  charge:=4+len(w.body)
  if e!=nil||nextID!=id||used+charge>maxMailPlain||extra+charge>8<<10{break}
  used+=charge
  extra+=charge
  added++
 }
 if added>0 {urgent=append(urgent,pending[:added]...)}
 return urgent,pending[added:]
}

func (a *mailAccountState) rc35PiggybackService(now time.Time)bool {
 tagged:=time.Duration(a.controlServiceMean.Load())
 at:=a.controlServiceAt.Load()
 if tagged<120*time.Millisecond||at<=0||!rc35Fresh(time.Unix(0,at),now,3*time.Second)||!a.mu.TryLock(){return false}
 p:=a.control
 ready:=a.ready&&!a.failed&&!a.writerRecovering&&!a.parking.Load()
 a.mu.Unlock()
 if !ready||p==nil{return false}
 command:=time.Duration(p.latency.Load())
 ca:=p.latencyAt.Load()
 return ca>0&&rc35Fresh(time.Unix(0,ca),now,2*time.Second)&&command>0&&command<=35*time.Millisecond&&tagged-command>=90*time.Millisecond
}
