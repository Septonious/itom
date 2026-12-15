package main

import (
 "encoding/json"
 "errors"
 "fmt"
 "time"
)

// Optional interface keeps historical comparative worker builds explicit:
// old binaries cannot pass a new path-specific qualification via RU PING.
type pathCaptureClient interface {
 BeginPathProbeCapture() bool
 EndPathProbeCapture() string
}
type pathPhaseMark struct {name string; at int64; adaptive string}
type capturedPathProbe struct {
 Token uint64
 Account string
 StartedAtUS,CompletedAtUS,RTTUS int64
 Scope byte
 Failure string
}
func collectPathEvidence(raw string,marks []pathPhaseMark,cutoff int64,started time.Time,r *result) error {
 var evidence struct {
  Samples []capturedPathProbe
  Dropped,SkippedAdaptive,SkippedPinned uint64
 }
 if err:=json.Unmarshal([]byte(raw),&evidence);err!=nil {return err}
 r.PathProbeCapture="production_mail_exit_v1"
 r.PathProbeDropped=evidence.Dropped
 r.PathProbeSkippedAdaptive=evidence.SkippedAdaptive
 r.PathProbeSkippedPinned=evidence.SkippedPinned
 wantScope:=byte(1)
 if r.EncryptedExit {wantScope=2}
 tokens:=make(map[uint64]bool)
 for _,p:=range evidence.Samples {
  if len(marks)==0 || p.StartedAtUS<marks[0].at || p.StartedAtUS>=cutoff {continue}
  phase:=""
  for i:=len(marks)-1;i>=0;i-- {
   if p.StartedAtUS >= marks[i].at {
    phase = marks[i].name
    if p.Account == "" && marks[i].adaptive != "" {
     phase = marks[i].adaptive
    }
    break
   }
  }
  if tokens[p.Token] {return fmt.Errorf("duplicate path probe token %d",p.Token)}
  tokens[p.Token]=true
  sample:=accountSample{Token:p.Token,ElapsedUS:max(0,p.CompletedAtUS-p.StartedAtUS),Account:p.Account,Phase:phase,SinceMS:(p.StartedAtUS-started.UnixMicro())/1000,RTTMS:float64(p.RTTUS)/1000,Scope:p.Scope,Error:p.Failure}
  if sample.Error=="" && (p.Token==0 || p.Scope!=wantScope || p.RTTUS<=0 || p.CompletedAtUS<p.StartedAtUS) {sample.Error="INVALID_PATH_EVIDENCE"}
  if p.Account=="" {r.AdaptiveSamples=append(r.AdaptiveSamples,sample)} else {r.AccountSamples=append(r.AccountSamples,sample)}
 }
 if evidence.Dropped!=0 {return fmt.Errorf("production probe capture overflow: %d",evidence.Dropped)}
 if len(r.AdaptiveSamples)==0 || len(r.AccountSamples)==0 {return errors.New("missing adaptive or same-account path samples")}
 return nil
}
