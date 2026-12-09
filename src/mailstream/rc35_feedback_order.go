package mailstream

import (
 "sort"
 "time"
)

// Estimate the number of serialized publication rounds before an admitted
// feedback batch can start. Prefer a short existing queue only on a writer
// that is already free: coalescing behind a slow tag adds an entire round.
func rc35FeedbackCost(service time.Duration, used, urgent, feedback int) time.Duration {
 cost:=max(service,5*time.Millisecond)*(1+time.Duration(used+urgent+(feedback+15)/16))
 if used==0 && urgent==0 && feedback>0 && feedback<16 {
  cost=max(service,5*time.Millisecond)
 }
 return cost
}

// This is an ordering hint only; the original carrier admission, grant,
// physical reservation and queue bounds still apply. Avoid changing fast
// service or idle traffic. All account locks are opportunistic.
func (l *IMAPLink) rc35FeedbackOrder(start int,allowed [20]bool,now time.Time) []int {
 last:=l.recentFeedbackBulk()
 if last==0 || !rc35Fresh(time.Unix(0,last),now,300*time.Millisecond){return nil}
 var storage [20]interactiveRoute
 routes:=storage[:0]
 measured,slow:=0,0
 for n:=0;n<len(l.accounts);n++ {
  i:=(start+n)%len(l.accounts)
  a:=l.accounts[i]
  cost:=24*time.Hour
  if allowed[i] && a.mu.TryLock(){
   p:=a.controlWriter
   if a.ready && !a.failed && !a.writerRecovering && p!=nil && !a.parking.Load() && !a.scaleBlocked.Load() && a.feedbackQueue!=nil {
    service:=80*time.Millisecond
    at,mean:=a.controlServiceAt.Load(),a.controlServiceMean.Load()
    if mean>0 && at>0 && rc35Fresh(time.Unix(0,at),now,3*time.Second){
     service=time.Duration(mean)
     measured++
     if service>=120*time.Millisecond {slow++}
    }
    cost=rc35FeedbackCost(service,len(p.interactiveTags),len(a.interactive),len(a.feedbackQueue))
   }
   a.mu.Unlock()
  }
  routes=append(routes,interactiveRoute{i,cost})
 }
 if measured<3 || slow*2<measured{return nil}
 sort.SliceStable(routes,func(i,j int)bool{return routes[i].cost/(10*time.Millisecond)<routes[j].cost/(10*time.Millisecond)})
 order:=make([]int,len(routes))
 for i,r:=range routes{order[i]=r.index}
 return order
}
