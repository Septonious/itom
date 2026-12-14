package tunnel

import (
 "context"
 "testing"
 "time"
 "itom.local/mailstream"
)
func TestRC33RotatingGroups(t *testing.T) {
 for n:=1;n<=20;n++ {
  accounts:=make([]string,n)
  for i:=range accounts {accounts[i]=string(rune('a'+i))}
  seen:=map[string]bool{}
  last:=""
  for len(seen)<n {
   g:=nextProbeGroup(accounts,last)
   if len(g)==0 || len(g)>(n+4)/5 {t.Fatal(n,g)}
   for _,a:=range g {if seen[a] {t.Fatal("duplicate before sweep",a)};seen[a]=true}
   last=g[len(g)-1]
  }
  if nextProbeGroup(accounts,last)[0]!=accounts[0] {t.Fatal("rotation did not wrap")}
 }
}
func TestRC33AccountWindow(t *testing.T) {
 now:=time.Now()
 var h accountRTTHistory
 h.record(mailstream.PathProbeResult{Token:1,Completed:now.Add(-7*time.Second),RTT:time.Millisecond})
 h.record(mailstream.PathProbeResult{Token:2,Completed:now.Add(-2*time.Second),RTT:50*time.Millisecond})
 h.record(mailstream.PathProbeResult{Token:4,Completed:now.Add(-time.Second),RTT:200*time.Millisecond})
 h.record(mailstream.PathProbeResult{Token:3,Completed:now,RTT:100*time.Millisecond})
 r:=h.snapshot(now)
 if r.MinMS!=50 || r.LatestMS!=200 || r.MedianMS!=100 || r.P95MS!=200 || r.P99MS!=200 || r.MaxMS!=200 || r.Samples!=3 {t.Fatal(r)}
 h.record(mailstream.PathProbeResult{Token:5,Completed:now,Err:context.DeadlineExceeded})
 r=h.snapshot(now)
 if r.LatestMS!=0 || r.Failures!=1 || r.MinMS!=50 {t.Fatal(r)}
 if r=h.snapshot(now.Add(4*time.Second));r.Samples!=3 || r.LatestMS!=0 {t.Fatal("sweep gap",r)}
 if r=h.snapshot(now.Add(7*time.Second));r.Samples!=0 || r.LatestMS!=0 {t.Fatal(r)}
}
