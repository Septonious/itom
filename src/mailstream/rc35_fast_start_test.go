package mailstream

import (
 "testing"
 "time"
)

func TestRC35FastStartupEvidenceAndBounds(t *testing.T) {
 if !rc35FastStartEnabled || !rc35StartupEnabled {t.Skip("opt-in ablation")}
 now:=time.Unix(1,0)
 var c rc35DeliveryController
 c.provider=rc35ProviderObservation{at:now,tagged:45*time.Millisecond,command:20*time.Millisecond,accounts:8}
 c.observeControl(90*time.Millisecond,now,false,false)
 if c.initialWindow(now)<=initialDeliveryWindow {t.Fatal("healthy startup not available")}
 c.begin(now)
 if !c.fastStartupActive(now)||c.pace!=0||c.rate!=0 {t.Fatal("startup seeded a rate or failed")}
 c.window=8<<20
 c.rate,c.pace=8_000_000,8_000_000
 if c.allowance(now,c.window)>4<<20||c.pacing(now,c.window)!=0 {t.Fatal("startup bound")}
 c.evidenceAt=now
 if c.fastStartupActive(now){t.Fatal("inflation did not stop probe")}
 c.evidenceAt=time.Time{}
 if c.fastStartupActive(now.Add(time.Second)){t.Fatal("expired probe")}
 if c.allowance(now.Add(time.Second),0)!=initialDeliveryWindow {t.Fatal("unconfirmed stale hint retained")}
 c.provider.command=100*time.Millisecond
 if c.initialWindow(now)!=initialDeliveryWindow{t.Fatal("slow command path accepted")}
}
