package mailstream

import (
	"testing"
	"time"
)

func TestRC19HomeProbeNeedsFreshIndependentFeedback(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive: true, rate: 16_000_000, limit: 20<<20,
		base: 65*time.Millisecond, saturatedBase: 200*time.Millisecond, bulkRTT: 280*time.Millisecond,
		controlBase: 45*time.Millisecond, controlRTT: 70*time.Millisecond, controlAt: now}
	w.observeHomeRate(280*time.Millisecond, now)
	w.observeHomeRate(280*time.Millisecond, now.Add(250*time.Millisecond))
	if w.homeRateCeiling() != 16_000_000 { t.Fatal("duplicate control observation raised cap") }
	w.controlAt = now.Add(260*time.Millisecond)
	w.observeHomeRate(280*time.Millisecond, w.controlAt)
	if w.homeRateCeiling() != 20_000_000 || w.homeProbe.raises != 1 { t.Fatalf("healthy measured path could not probe: %+v", w.homeProbe) }
	w.rate = 20_000_000
	w.controlAt = now.Add(time.Second)
	w.observeHomeRate(280*time.Millisecond, w.controlAt)
	w.controlAt = now.Add(1300*time.Millisecond)
	w.observeHomeRate(280*time.Millisecond, w.controlAt)
	if w.homeRateCeiling() != 25_000_000 { t.Fatal("second healthy probe did not advance") }
	w.controlRTT, w.bulkRTT = 160*time.Millisecond, 450*time.Millisecond
	w.controlAt = now.Add(2*time.Second)
	w.observeHomeRate(450*time.Millisecond, w.controlAt)
	if w.homeRateCeiling() != 18_750_000 || w.homeProbe.cuts != 1 { t.Fatal("shared queue did not roll back probe") }
}

func TestRC19HomeProbeStaleFeedbackAndSlowLink(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive:true, rate: 24_000_000, saturatedBase: 200*time.Millisecond,
		base:80*time.Millisecond, bulkRTT:300*time.Millisecond, controlBase:60*time.Millisecond,
		controlAt:now, controlRTT:70*time.Millisecond, homeProbe:homeProbeState{ceiling:32_000_000}}
	w.observeHomeRate(300*time.Millisecond, now.Add(2*time.Second))
	if w.homeRateCeiling() != 24_000_000 { t.Fatal("stale feedback retained full probe") }
	w.saturatedBase = 450*time.Millisecond
	w.observeHomeRate(450*time.Millisecond, now.Add(3*time.Second))
	if w.homeBudgetActive() || w.homeProbe.ceiling != 0 { t.Fatal("fast-path state leaked to slow path") }
}

func TestRC19QueueGuardEarlyRecoveryRequiresBothPaths(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{adaptive:true, rate:5_000_000, limit:8<<20, bulkFlight:4<<20,
		base:220*time.Millisecond, saturatedBase:450*time.Millisecond, bulkRTT:850*time.Millisecond,
		controlBase:210*time.Millisecond, last:now}
	w.observeInteractive(480*time.Millisecond, now)
	w.observeInteractive(480*time.Millisecond, now.Add(200*time.Millisecond))
	if !now.Add(200*time.Millisecond).Before(w.queueGuardUntil) { t.Fatal("fixture did not arm guard") }
	w.observeInteractive(220*time.Millisecond, now.Add(700*time.Millisecond))
	w.observeInteractive(220*time.Millisecond, now.Add(950*time.Millisecond))
	if w.queueGuardRecoveries != 0 { t.Fatal("control-only recovery released queue") }
	w.bulkRTT = 500*time.Millisecond
	w.last = now.Add(990*time.Millisecond)
	w.bulkSampleAt = w.last
	w.observeInteractive(220*time.Millisecond, now.Add(time.Second))
	w.observeInteractive(220*time.Millisecond, now.Add(1050*time.Millisecond))
	if w.queueGuardRecoveries != 0 { t.Fatal("compressed recovery samples counted") }
	w.observeInteractive(220*time.Millisecond, now.Add(1200*time.Millisecond))
	if w.queueGuardRecoveries != 1 || now.Add(1200*time.Millisecond).Before(w.queueGuardUntil) || !w.pacer.guarded {
		t.Fatal("healthy full-path recovery failed or disabled burst smoothing")
	}
}

func TestRC19FullRoundBaselineNeedsFreshControl(t *testing.T) {
	now := time.Unix(100, 0)
	w := deliveryWindow{rate:5_000_000, base:90*time.Millisecond, saturatedBase:350*time.Millisecond,
		bulkRTT:400*time.Millisecond, controlBase:90*time.Millisecond, controlRTT:110*time.Millisecond, controlAt:now}
	if !w.lowQueueAt(now) { t.Fatal("healthy full-body round stalled growth") }
	if w.lowQueueAt(now.Add(time.Second)) { t.Fatal("stale control allowed growth") }
	w.controlRTT = 200*time.Millisecond
	if w.lowQueueAt(now) { t.Fatal("inflated control allowed growth") }
	w.controlRTT = 110*time.Millisecond
	w.rate = 875_000
	if w.lowQueueAt(now) { t.Fatal("slow bearer expanded full-round growth") }
}
