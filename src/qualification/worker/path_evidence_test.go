package main

import (
 "encoding/json"
 "testing"
 "time"
)
func TestRC34EvidenceAttributesByLaunchAndRejectsLegacy(t *testing.T) {
 marks:=[]pathPhaseMark{{name:"idle",at:1000},{name:"download",at:2000}}
 samples:=[]capturedPathProbe{
  {Token:1,StartedAtUS:1900,CompletedAtUS:2100,RTTUS:200,Scope:2},
  {Token:2,Account:"a01",StartedAtUS:2200,CompletedAtUS:2600,RTTUS:400,Scope:2},
  {Token:3,StartedAtUS:2300,CompletedAtUS:2600,RTTUS:300,Scope:1},
  {Token:4,Account:"a01",StartedAtUS:3000,CompletedAtUS:3500,RTTUS:500,Scope:2},
 }
 raw,_:=json.Marshal(map[string]any{"Samples":samples})
 r:=result{EncryptedExit:true}
 if e:=collectPathEvidence(string(raw),marks,3000,time.UnixMicro(1000),&r);e!=nil {t.Fatal(e)}
 if len(r.AdaptiveSamples)!=2 || len(r.AccountSamples)!=1 || r.AdaptiveSamples[0].Phase!="idle" || r.AccountSamples[0].ElapsedUS!=400 || r.AccountSamples[0].Phase!="download" || r.AdaptiveSamples[1].Error=="" {t.Fatalf("bad evidence %+v",r)}
 r=result{EncryptedExit:true}
 if e:=collectPathEvidence("{}",marks,3000,time.UnixMicro(1000),&r);e==nil {t.Fatal("missing production evidence accepted")}
 raw,_=json.Marshal(map[string]any{"Samples":samples,"Dropped":1})
 r=result{EncryptedExit:true}
 if e:=collectPathEvidence(string(raw),marks,3000,time.UnixMicro(1000),&r);e==nil {t.Fatal("censored evidence accepted")}
}

func TestLightPathEvidenceByLaunch(t *testing.T) {
	marks := []pathPhaseMark{
		{name: "burst_100k", at: 1000, adaptive: "1_burst_100k"},
		{name: "burst_100k", at: 9000, adaptive: "9_burst_100k"},
	}
	samples := []capturedPathProbe{
		{Token: 1, StartedAtUS: 8900, CompletedAtUS: 9100, RTTUS: 200, Scope: 2},
		{Token: 2, StartedAtUS: 9000, CompletedAtUS: 9300, RTTUS: 300, Scope: 2},
		{Token: 3, Account: "a02", StartedAtUS: 9500, CompletedAtUS: 9800, RTTUS: 300, Scope: 2},
	}
	raw, _ := json.Marshal(map[string]any{"Samples": samples})
	r := result{EncryptedExit: true}
	if err := collectPathEvidence(string(raw), marks, 10000, time.UnixMicro(1000), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.AdaptiveSamples) != 2 || len(r.AccountSamples) != 1 ||
		r.AdaptiveSamples[0].Phase != "1_burst_100k" || r.AdaptiveSamples[1].Phase != "9_burst_100k" ||
		r.AccountSamples[0].Phase != "burst_100k" {
		t.Fatalf("incorrect light attribution %+v", r)
	}
}
