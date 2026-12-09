package mailstream

import (
 "testing"
 "time"
)
func TestRC35ReceiptBatchDelayBounded(t *testing.T){
 now:=time.Unix(1,0)
 normal:=8*time.Millisecond
 o:=rc35ProviderObservation{at:now,tagged:180*time.Millisecond,command:8*time.Millisecond,accounts:8}
 if d:=rc35ReceiptBatchDelay(o,now,normal);d!=36*time.Millisecond{t.Fatal(d)}
 o.tagged=time.Second
 if d:=rc35ReceiptBatchDelay(o,now,normal);d!=40*time.Millisecond{t.Fatal(d)}
 if d:=rc35ReceiptBatchDelay(o,now.Add(time.Second),normal);d!=normal{t.Fatal("stale service",d)}
 o.command=100*time.Millisecond
 if d:=rc35ReceiptBatchDelay(o,now,normal);d!=normal{t.Fatal("slow direct command",d)}
}
