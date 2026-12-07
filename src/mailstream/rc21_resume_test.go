package mailstream

import (
	"testing"
	"time"
)

func TestRC21FastResumeRequiresNewEvidence(t *testing.T) {
	now := time.Unix(100,0)
	ready := deliveryWindow{adaptive:true, last:now.Add(-4*time.Second), rate:30_000_000, limit:8<<20,
		base:80*time.Millisecond,saturatedBase:200*time.Millisecond,bulkRTT:240*time.Millisecond,
		controlBase:60*time.Millisecond,controlRTT:70*time.Millisecond,controlAt:now,
		homeProbe:homeProbeState{ceiling:32_000_000}}
	w:=ready
	m:=w.sent(32<<10,now,true)
	if w.warmRestarts!=1 || w.allowanceAt(now)!=2<<20 || w.pacingRate(now)!=16_000_000 {t.Fatalf("bounded resume missing: %+v",w.resume)}
	w.delivered(32<<10,240*time.Millisecond,now.Add(240*time.Millisecond),true,m)
	if w.warmAccepted!=1 || w.homeRateCeiling()!=16_000_000 || w.rate!=0 || w.ratePeak!=0 {t.Fatal("valid resume did not preserve bounded hint")}
	w=ready
	m=w.sent(32<<10,now,true)
	w.delivered(32<<10,500*time.Millisecond,now.Add(500*time.Millisecond),true,m)
	if w.warmAccepted!=0 || w.homeProbe.ceiling!=0 {t.Fatal("slow new receipt accepted historical capacity")}
	w=ready
	w.controlAt=now.Add(-time.Second)
	if w.resumeAt(now).window!=0 {t.Fatal("stale control accepted")}
	w=ready
	w.saturatedBase=500*time.Millisecond
	if w.resumeAt(now).window!=0 {t.Fatal("slow path accepted home hint")}
	w=ready
	w.controlSlowUntil=now.Add(time.Second)
	if w.resumeAt(now).window!=0 {t.Fatal("active queue accepted home hint")}
}

func TestRC21DrainedGuardNeedsFreshData(t *testing.T) {
	now:=time.Unix(100,0)
	w:=deliveryWindow{adaptive:true,rate:5_000_000,limit:4<<20,base:200*time.Millisecond,saturatedBase:400*time.Millisecond,bulkRTT:440*time.Millisecond,controlBase:100*time.Millisecond,queueGuardSince:now,queueGuardUntil:now.Add(3*time.Second),pacer:bulkPacer{guarded:true}}
	w.last=now.Add(-time.Millisecond)
	w.observeInteractive(110*time.Millisecond,now.Add(600*time.Millisecond))
	w.observeInteractive(110*time.Millisecond,now.Add(800*time.Millisecond))
	if w.queueGuardRecoveries!=0 {t.Fatal("stale data released guard")}
	w.last=now.Add(850*time.Millisecond)
	w.bulkSampleAt = w.last
	w.observeInteractive(110*time.Millisecond,now.Add(900*time.Millisecond))
	w.observeInteractive(110*time.Millisecond,now.Add(1100*time.Millisecond))
	if w.queueGuardRecoveries!=1 || !w.pacer.guarded {t.Fatal("drained healthy path did not recover")}
}
