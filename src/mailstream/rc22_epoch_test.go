package mailstream

import (
	"testing"
	"time"
)

func TestRC22ColdAdmissionDoesNotReusePreviousFlight(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive:true, last:now.Add(-4*time.Second), rate:10_000_000, limit:8<<20,
		base:80*time.Millisecond, saturatedBase:200*time.Millisecond, bulkRTT:240*time.Millisecond}
	if w.publicationAllowanceAt(now) != initialDeliveryWindow || w.pacingRate(now) != 0 {
		t.Fatal("cold preflight reused previous flight or pace")
	}
	w.sent(64<<10,now,true)
	if !w.newBulkEpoch || w.allowanceAt(now) != initialDeliveryWindow || w.publicationAllowanceAt(now) != initialDeliveryWindow {
		t.Fatal("cold epoch opened old flight before new receipt")
	}
}

func TestRC22WarmAdmissionAndGuardExpiry(t *testing.T) {
	now := time.Unix(100,0)
	w := deliveryWindow{adaptive:true,last:now.Add(-4*time.Second),rate:30_000_000,limit:8<<20,
		base:80*time.Millisecond,saturatedBase:200*time.Millisecond,bulkRTT:240*time.Millisecond,
		controlBase:60*time.Millisecond,controlRTT:70*time.Millisecond,controlAt:now,
		homeProbe:homeProbeState{ceiling:32_000_000}}
	if w.publicationAllowanceAt(now)!=2<<20 || w.pacingRate(now)!=16_000_000 {
		t.Fatal("fresh warm preflight not bounded")
	}
	w.queueGuardSince=now.Add(-time.Second)
	w.queueGuardUntil=now.Add(2*time.Second)
	if w.publicationAllowanceAt(now)!=initialDeliveryWindow { t.Fatal("guard permitted warm preflight") }
	w.sent(64<<10,now,true)
	if !now.Before(w.queueGuardUntil) || !w.pacer.guarded || w.warmRestarts!=0 {
		t.Fatal("first new publication erased active guard")
	}
}

func TestRC22RetryReceiptCannotProveGuardRecovery(t *testing.T) {
	now := time.Unix(100,0)
	w:=deliveryWindow{adaptive:true,rate:5_000_000,ratePeak:5_000_000,ratePeakAt:now,limit:4<<20,
		base:200*time.Millisecond,saturatedBase:400*time.Millisecond,bulkRTT:440*time.Millisecond,
		controlBase:100*time.Millisecond,queueGuardSince:now,queueGuardUntil:now.Add(3*time.Second),
		last:now.Add(-time.Millisecond),bulkSampleAt:now.Add(-time.Millisecond),bulkFlight:1<<20,flight:1<<20,pacer:bulkPacer{guarded:true}}
	m:=w.sent(64<<10,now.Add(400*time.Millisecond),true)
	w.delivered(64<<10,0,now.Add(500*time.Millisecond),true,m)
	if w.freshGuardData(now.Add(600*time.Millisecond)) { t.Fatal("ambiguous retry receipt refreshed RTT evidence") }
	w.observeInteractive(110*time.Millisecond,now.Add(600*time.Millisecond))
	w.observeInteractive(110*time.Millisecond,now.Add(800*time.Millisecond))
	if w.queueGuardRecoveries!=0 { t.Fatal("ambiguous receipt released guard") }
	m=w.sent(64<<10,now.Add(900*time.Millisecond),true)
	w.delivered(64<<10,420*time.Millisecond,now.Add(1320*time.Millisecond),true,m)
	w.observeInteractive(110*time.Millisecond,now.Add(1400*time.Millisecond))
	w.observeInteractive(110*time.Millisecond,now.Add(1600*time.Millisecond))
	if w.queueGuardRecoveries!=1 { t.Fatal("fresh unambiguous receipt did not release healthy drained path") }
}
