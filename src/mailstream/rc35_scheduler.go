package mailstream

import (
 "sort"
 "time"
)

// Rank interactive work on the measured independent writer service, never on
// DNS receipt RTT or the bulk sender's rate estimate. Keep round-robin
// exploration and the existing actual admission checks in sendClassMode.
func (l *IMAPLink) rc35InteractiveOrder(start int, allowed [20]bool, excluded *mailAccountState) []int {
 if l.recentFeedbackBulk()==0 || time.Since(time.Unix(0,l.recentFeedbackBulk()))>=time.Second {
  return l.idleInteractiveOrder(start,allowed,excluded)
 }
 if start%5==0 {return nil}
 now:=time.Now()
 var storage [20]interactiveRoute
 routes:=storage[:0]
 measured:=0
 for n:=range l.accounts {
  i:=(start+n)%len(l.accounts)
  a:=l.accounts[i]
  cost:=24*time.Hour
  if allowed[i] && a!=excluded && a.mu.TryLock() {
   p:=a.controlWriter
   if a.ready && !a.failed && !a.writerRecovering && p!=nil && !a.parking.Load() && !a.scaleBlocked.Load() {
    // Unknown paths retain an exploration opportunity without being
    // preferred merely because they have no recorded service samples.
    service:=80*time.Millisecond
    at,mean:=a.controlServiceAt.Load(),a.controlServiceMean.Load()
    if mean>0 && at>0 && !now.Before(time.Unix(0,at)) && now.Sub(time.Unix(0,at))<=15*time.Second {
     service=time.Duration(mean+a.controlServiceJitter.Load())
     measured++
    }
    service=max(service,5*time.Millisecond)
    cost=service+time.Duration(len(a.interactive)+len(p.interactiveTags))*max(10*time.Millisecond,service/2)
    // Feedback owns a reserved opportunity. Do not repeatedly choose a
    // writer with queued feedback over another equally ready path.
    if len(a.feedbackQueue)>0 {cost+=max(5*time.Millisecond,service/4)}
   }
   a.mu.Unlock()
  }
  routes=append(routes,interactiveRoute{i,cost})
 }
 if measured<2 {return nil}
 sort.SliceStable(routes,func(i,j int)bool{return routes[i].cost/(10*time.Millisecond)<routes[j].cost/(10*time.Millisecond)})
 order:=make([]int,len(routes))
 for i,r:=range routes {order[i]=r.index}
 return order
}
