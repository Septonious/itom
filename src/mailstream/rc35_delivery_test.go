package mailstream

import (
 "testing"
 "time"
)

func TestRC35ControllerSeparatesReceiptRoutes(t *testing.T) {
 var c rc35DeliveryController
 now:=time.Unix(1,0)
 c.begin(now)
 c.observeControl(20*time.Millisecond,now,true,false)
 c.observeControl(180*time.Millisecond,now,false,false)
 c.lanes[1].bulk(initialDeliveryWindow,50*time.Millisecond,true,now)
 c.lanes[0].bulk(initialDeliveryWindow,220*time.Millisecond,true,now)
 c.observeControl(5*time.Millisecond,now,false,true)
 if c.lanes[0].controlBase!=180*time.Millisecond {t.Fatal("DNS-forward sample polluted mail baseline")}
 if c.lanes[1].controlBase!=20*time.Millisecond {t.Fatal("return route was mixed")}
 if h,i:=c.lanes[0].evidence(now);!h||i {t.Fatal("slow intrinsic mail service was treated as congestion")}
 c.active=1
 c.evidenceAt=now
 c.receipt(65536,220*time.Millisecond,now.Add(10*time.Millisecond),false,false,true,0)
 if c.active!=0||!c.evidenceAt.IsZero() {t.Fatal("route change inherited old congestion evidence")}
}

func TestRC35ControllerPreservesRateOnSparseSampleAndStallBound(t *testing.T) {
 var c rc35DeliveryController
 now:=time.Unix(1,0)
 c.begin(now)
 c.rate,c.pace,c.window=20_000_000,20_000_000,2<<20
 c.receipt(4096,100*time.Millisecond,now.Add(250*time.Millisecond),false,false,false,20000)
 if c.rate!=20_000_000||c.pace!=20_000_000 {t.Fatal("application-limited sample reduced measured rate")}
 later:=now.Add(3*time.Second)
 if c.allowance(later,2<<20)!=initialDeliveryWindow || c.pacing(later,2<<20)>1_000_000 {t.Fatal("stalled flight not bounded")}
}

func TestRC35ControllerCutsOnlyOnMatchedInflation(t *testing.T) {
 var c rc35DeliveryController
 now:=time.Unix(1,0)
 c.begin(now)
 c.rate,c.pace,c.window=20_000_000,20_000_000,2<<20
 c.lanes[0]=rc35ReceiptLane{controlBase:20*time.Millisecond,controlMean:200*time.Millisecond,controlAt:now,bulkBase:50*time.Millisecond,bulkMean:300*time.Millisecond,bulkAt:now}
 c.lanes[1]=rc35ReceiptLane{controlBase:20*time.Millisecond,controlMean:20*time.Millisecond,controlAt:now,bulkBase:50*time.Millisecond,bulkMean:50*time.Millisecond,bulkAt:now}
 c.receipt(512<<10,300*time.Millisecond,now.Add(100*time.Millisecond),false,false,true,20_000_000)
 c.receipt(512<<10,300*time.Millisecond,now.Add(400*time.Millisecond),false,false,true,20_000_000)
 if c.cuts!=1||!c.draining||c.pace>=20_000_000 {t.Fatal("corroborated congestion did not reduce pacing")}
}
