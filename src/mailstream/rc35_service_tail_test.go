package mailstream

import (
 "testing"
 "time"
)

func TestRC35ProviderTailRequiresFreshPairedService(t *testing.T) {
 now:=time.Unix(1,0)
 o:=rc35ProviderObservation{at:now,tagged:185*time.Millisecond,command:8*time.Millisecond,accounts:8}
 if !o.tail(now){t.Fatal("tagged service disparity not recognized")}
 if o.tail(now.Add(time.Second)){t.Fatal("stale observation")}
 o.command=100*time.Millisecond
 if o.tail(now){t.Fatal("slow direct command misidentified")}
 o.command=8*time.Millisecond
 o.accounts=2
 if o.tail(now){t.Fatal("insufficient stable grant evidence")}
}

func TestRC35ServiceTailReceiptFundedFlight(t *testing.T) {
 if !rc35ServiceTailEnabled {t.Skip("opt-in ablation")}
 now:=time.Unix(1,0)
 var c rc35DeliveryController
 c.begin(now)
 c.provider=rc35ProviderObservation{at:now,tagged:185*time.Millisecond,command:8*time.Millisecond,accounts:8}
 c.rate,c.pace=1_000_000,1_000_000
 for i:=1;i<=8;i++ {
  c.receipt(128<<10,200*time.Millisecond,now.Add(time.Duration(i)*50*time.Millisecond),false,true,true,2_000_000)
 }
 if c.window<=initialDeliveryWindow||c.window>initialDeliveryWindow+8*(128<<10)||c.window>c.providerCap(now){t.Fatal("receipt-funded cap violated",c.window)}
 if c.pacing(now.Add(400*time.Millisecond),c.window)!=0{t.Fatal("partial envelope pacing remains")}
 if c.providerCap(now.Add(time.Second))!=0{t.Fatal("stale mode")}
 if c.allowance(now.Add(3*time.Second),c.window)!=initialDeliveryWindow{t.Fatal("stall bound lost")}
}
