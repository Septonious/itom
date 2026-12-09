package tunnel
import (
 "context"
 "net"
 "testing"
 "time"
 "itom.local/core/relay"
)
func TestExitProbeScopeAndFreshness(t *testing.T) {
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second)
 defer cancel()
 for _,tc:=range []struct{scope byte;route string}{{relay.RTTDirect,"direct"},{relay.RTTExit,"exit"}} {
  c:=relay.OpenRTTEcho(ctx,tc.scope)
  for range 2 {
   rtt,route,err:=measureExitEcho(ctx,c)
   if err!=nil || rtt<=0 || route!=tc.route {t.Fatalf("probe %v %q %v",rtt,route,err)}
  }
  c.Close()
 }
 c:=&Client{}
 now:=time.Now()
 c.probe.RTTMillis=29
 if c.exitRTTLocked(now)!=0 {t.Fatal("ingress substituted")}
 c.exitProbe=ExitProbeSnapshot{ProbeSnapshot:ProbeSnapshot{RTTMillis:250,SampledAtMS:now.UnixMilli()},Route:"exit"}
 if c.exitRTTLocked(now)!=250 || c.exitRTTLocked(now.Add(9*time.Second))!=0 {t.Fatal("freshness")}
 c.exitProbe.Failure="FAILED"
 if c.exitRTTLocked(now)!=0 {t.Fatal("failed probe displayed")}
 a,b:=net.Pipe()
 defer a.Close()
 defer b.Close()
 bad,stop:=context.WithTimeout(ctx,10*time.Millisecond)
 defer stop()
 if _,_,err:=measureExitEcho(bad,a);err==nil {t.Fatal("silent peer succeeded")}
}
