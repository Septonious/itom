package mailstream

import (
 "testing"
 "time"
)

func TestRC35DiscoverySimplexLatchesReverseBulk(t *testing.T) {
 if !rc35DiscoverySimplexEnabled || !rc35DiscoveryCadenceEnabled {t.Skip("opt-in ablation")}
 now:=time.Unix(10,0)
 var c rc35DeliveryController
 c.begin(now)
 c.demand=true
 c.healthyAt=now
 at:=now.Add(250*time.Millisecond)
 c.provider=rc35ProviderObservation{at:at,tagged:40*time.Millisecond,command:8*time.Millisecond,accounts:8}
 c.lanes[0].controlMean=80*time.Millisecond
 c.reverseBulkAt=now.Add(-time.Millisecond)
 if !c.fastDiscovery(at,true,false) {t.Fatal("prior sequential download blocked new upload epoch")}
 c.reverseBulkAt=now.Add(100*time.Millisecond)
 if c.fastDiscovery(at,true,false)||!c.discoveryDuplexBlocked||c.discoveryDuplexBlocks!=1{t.Fatal("duplex detection failed")}
 c.reverseBulkAt=time.Time{}
 if c.fastDiscovery(at,true,false)||c.discoveryDuplexBlocks!=1{t.Fatal("brief reverse gap restarted probe")}
 next:=now.Add(10*time.Second)
 c.begin(next)
 c.demand=true
 c.healthyAt=next
 at=next.Add(250*time.Millisecond)
 c.provider.at=at
 c.lanes[0].controlMean=80*time.Millisecond
 if !c.fastDiscovery(at,true,false){t.Fatal("new quiet epoch failed to re-enable discovery")}
}
