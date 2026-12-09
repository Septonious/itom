package mailstream

import (
 "testing"
 "time"
)

func TestRC35DiscoveryCadenceFreshDemandAndSafety(t *testing.T) {
 if !rc35DiscoveryCadenceEnabled {t.Skip("opt-in ablation")}
 now:=time.Unix(1,0)
 var c rc35DeliveryController
 c.begin(now)
 c.demand=true
 c.healthyAt=now
 at:=now.Add(250*time.Millisecond)
 c.provider=rc35ProviderObservation{at:at,tagged:40*time.Millisecond,command:8*time.Millisecond,accounts:8}
 c.lanes[0].controlMean=80*time.Millisecond
 if !c.fastDiscovery(at,true,false) {t.Fatal("fresh healthy demand rejected")}
 if c.fastDiscovery(at,false,false)||c.fastDiscovery(at,true,true){t.Fatal("unmatched or inflated path accepted")}
 c.active=1
 if c.fastDiscovery(at,true,false){t.Fatal("DNS return path accepted")}
 c.active=0
 c.draining=true
 if c.fastDiscovery(at,true,false){t.Fatal("draining path accepted")}
 c.draining=false
 c.cuts++
 if c.fastDiscovery(at,true,false){t.Fatal("previous cut ignored")}
 c.cuts--
 c.demand=false
 if c.fastDiscovery(at,true,false){t.Fatal("application-limited path accepted")}
 c.demand=true
 c.provider.tagged=180*time.Millisecond
 if c.fastDiscovery(at,true,false){t.Fatal("slow publication path accepted")}
 c.provider.tagged=40*time.Millisecond
 if c.fastDiscovery(at.Add(time.Second),true,false){t.Fatal("stale observation accepted")}
 c.provider.at=now.Add(4*time.Second)
 if c.fastDiscovery(c.provider.at,true,false){t.Fatal("expired epoch accepted")}
}

func TestRC35DiscoveryCadenceUsesNewReceipts(t *testing.T) {
 if !rc35DiscoveryCadenceEnabled {t.Skip("opt-in ablation")}
 now:=time.Unix(1,0)
 var c rc35DeliveryController
 c.begin(now)
 c.rate,c.pace=4_000_000,4_000_000
 c.healthyAt=now
 at:=now.Add(250*time.Millisecond)
 c.provider=rc35ProviderObservation{at:at,tagged:40*time.Millisecond,command:8*time.Millisecond,accounts:8}
 c.observeControl(80*time.Millisecond,at,false,false)
 c.lanes[0].bulk(512<<10,80*time.Millisecond,true,at)
 c.receipt(1<<20,80*time.Millisecond,at,false,true,true,10_000_000)
 if c.discoveryFastSteps!=1||c.pace<=4_000_000||c.pace>2*c.rate {t.Fatal("unbounded or absent receipt-funded probe",c.pace,c.rate,c.discoveryFastSteps)}
}
