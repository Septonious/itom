package mailstream

import (
 "testing"
 "time"
)

func TestRC35StartupHintBoundedAndUnconfirmed(t *testing.T) {
 if !rc35StartupEnabled || !rc35ServiceTailEnabled {t.Skip("opt-in ablation")}
 now:=time.Unix(1,0)
 var c rc35DeliveryController
 c.provider=rc35ProviderObservation{at:now,tagged:200*time.Millisecond,command:8*time.Millisecond,accounts:8}
 want:=max(initialDeliveryWindow,min(2<<20,8*maxBulkMailPlain/2))
 if got:=c.initialWindow(now);got!=want{t.Fatal(got,want)}
 c.begin(now)
 if c.window!=want||c.rate!=0||c.pace!=0{t.Fatal("startup hint contaminated rate estimate")}
 if c.allowance(now.Add(800*time.Millisecond),c.window)!=initialDeliveryWindow{t.Fatal("stale unconfirmed hint retained")}
 c.receipt(65536,200*time.Millisecond,now.Add(250*time.Millisecond),false,false,true,1_000_000)
 if c.startupHintUnconfirmed{t.Fatal("new authenticated receipt not recognized")}
 if c.allowance(now.Add(3*time.Second),c.window)!=initialDeliveryWindow{t.Fatal("stall bound lost")}
 c.draining=true
 if c.initialWindow(now)!=initialDeliveryWindow{t.Fatal("guard bypassed")}
 c.draining=false
 c.provider.command=100*time.Millisecond
 if c.initialWindow(now)!=initialDeliveryWindow{t.Fatal("slow command path accepted")}
}
