package tunnel

import (
 "encoding/json"
 "testing"
 "time"

 "itom.local/mailstream"
)
func TestRC34CaptureBoundsAndLifecycle(t *testing.T) {
 c:=&Client{}
 if c.BeginPathProbeCapture() {t.Fatal("non-mail transport accepted")}
 now:=time.Now()
 p:=&pathProbeCapture{Samples:make([]pathProbeEvidence,pathCaptureLimit-1)}
 r:=mailstream.PathProbeResult{Token:9,Started:now,Completed:now.Add(100*time.Millisecond),RTT:100*time.Millisecond,Scope:2}
 p.add(r)
 p.add(r)
 if len(p.Samples)!=pathCaptureLimit || p.Dropped!=1 {t.Fatal("unbounded capture")}
 c.pathCapture=&pathProbeCapture{}
 c.recordPathRTT(r)
 c.notePathProbeSkip("")
 c.notePathProbeSkip("a01")
 var capture pathProbeCapture
 if err:=json.Unmarshal([]byte(c.EndPathProbeCapture()),&capture);err!=nil {t.Fatal(err)}
 if len(capture.Samples)!=1 || capture.Samples[0].Scope!=2 || capture.Samples[0].RTTUS!=100000 || capture.SkippedAdaptive!=1 || capture.SkippedPinned!=1 {t.Fatalf("invalid capture %+v",capture)}
 if c.pathCapture!=nil || c.EndPathProbeCapture()!="{}" {t.Fatal("capture did not stop")}
 if mainProbeTick!=500*time.Millisecond || accountGroupTick!=500*time.Millisecond || ingressProbeTick!=8*time.Second || accountWindow!=6*time.Second {t.Fatal("unexpected cadence")}
}
