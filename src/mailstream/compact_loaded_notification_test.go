package mailstream

import (
	"testing"
	"time"
)

func TestRC3LoadedControlNotificationPolicy(t *testing.T) {
	now := time.Now()
	tune := compactTuning{quietControlNotifications: true, auditedQuietNotifications: true, interruptibleQuietNotifications: true, loadedControlNotifications: true, quietOnlyCombined: true, interactiveHedge: true}
	io := &compactSessionIO{tuning: tune}
	l := &compactApplicationLink{io: io}
	l.bufferedBulk.Store(1)
	l.updateQuietPolicy(false, true, now)
	if !l.quietReadNotifications(false, now) || io.fastPolicy(io.tuning.interactiveHedge) {
		t.Fatal("desktop CONTROL reader and speculative writer policy not independent")
	}
	if l.quietReadNotifications(true, now) {
		t.Fatal("cellular notification path enabled")
	}
	io.tuning.auditedQuietNotifications = false
	if l.quietReadNotifications(false, now) {
		t.Fatal("unaudited loaded reader enabled")
	}
	io.tuning.auditedQuietNotifications = true
	io.tuning.interruptibleQuietNotifications = false
	if l.quietReadNotifications(false, now) {
		t.Fatal("non-interruptible loaded reader enabled")
	}
}

func TestRC3LoadedControlNotificationCarrier(t *testing.T) {
	tune := compactDefaultTuning()
	tune.useCurrentRuntime = true
	tune.quietControlNotifications, tune.auditedQuietNotifications, tune.interruptibleQuietNotifications, tune.loadedControlNotifications = true, true, true, true
	tune.quietOnlyCombined = true
	tune.controlPipeline, tune.receiptPipeline, tune.loadedControlPipeline = true, true, true
	tune.hedgeAccountIsolation, tune.responseIsolation, tune.interactiveHedge, tune.dataHedge, tune.tripleDataHedge = true, true, true, true, true
	tune.smallServiceRanking = true
	// Force the actual runtime through DATA rotation while CONTROL readers
	// use the loaded notification policy. The fixture checks retirement too.
	tune.rotateBytes = 512 << 10
	runCompactCarrierWithSkew(t, tune, 4<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}

func TestRC3AuditedQuietWatchdogEndsOnBulk(t *testing.T) {
	io := &compactSessionIO{tuning: compactTuning{auditedQuietNotifications: true, interruptibleQuietNotifications: true, longAuditedQuietNotifications: true}, quietFastPath: true}
	r := &compactAsyncReaders{io: io}
	first, long := r.notificationEpoch(true)
	if first == nil || !long {
		t.Fatal("quiet epoch missing")
	}
	second, long := r.notificationEpoch(true)
	if first != second || !long {
		t.Fatal("quiet epoch churn")
	}
	io.quietFastPath = false
	next, long := r.notificationEpoch(true)
	if next == nil || next == first || long {
		t.Fatal("loaded watchdog retained quiet epoch")
	}
	select {
	case <-first:
	default:
		t.Fatal("quiet reader not interrupted")
	}
	r.notificationEpoch(false)
	select {
	case <-next:
	default:
		t.Fatal("cellular/disabled reader not interrupted")
	}
}

func TestRC3LongAuditedQuietCarrier(t *testing.T) {
	tune := compactDefaultTuning()
	tune.useCurrentRuntime = true
	tune.quietControlNotifications, tune.auditedQuietNotifications, tune.interruptibleQuietNotifications, tune.loadedControlNotifications, tune.longAuditedQuietNotifications = true, true, true, true, true
	tune.quietOnlyCombined = true
	tune.controlPipeline, tune.receiptPipeline, tune.loadedControlPipeline = true, true, true
	tune.hedgeAccountIsolation, tune.responseIsolation, tune.interactiveHedge, tune.dataHedge, tune.tripleDataHedge = true, true, true, true, true
	tune.smallServiceRanking = true
	tune.rotateBytes = 512 << 10
	runCompactCarrierWithSkew(t, tune, 4<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}
