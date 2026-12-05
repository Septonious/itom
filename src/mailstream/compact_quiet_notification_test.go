package mailstream

import (
	"testing"
	"time"
)

func TestRC3QuietNotificationPolicy(t *testing.T) {
	now := time.Now()
	l := &compactApplicationLink{io: &compactSessionIO{tuning: compactTuning{quietControlNotifications: true}}}
	if !l.quietReadNotifications(false, now) {
		t.Fatal("quiet path not eligible")
	}
	l.bufferedBulk.Store(1)
	if l.quietReadNotifications(false, now) {
		t.Fatal("queued bulk eligible")
	}
	l.bufferedBulk.Store(0)
	l.lastBulkActivity = now.Add(-time.Millisecond)
	if l.quietReadNotifications(false, now) {
		t.Fatal("active bulk eligible")
	}
	l.lastBulkActivity = now.Add(-2 * time.Second)
	if l.quietReadNotifications(true, now) {
		t.Fatal("cellular eligible")
	}
	l.io.tuning.quietControlNotifications = false
	if l.quietReadNotifications(false, now) {
		t.Fatal("default off failed")
	}
}
func TestRC3CombinedQuietNotificationCarrier(t *testing.T) {
	tune := compactDefaultTuning()
	tune.useCurrentRuntime = true
	tune.quietControlNotifications = true
	tune.controlPipeline, tune.priorityReceiptIsolation, tune.setupOnControl = true, true, true
	tune.interactiveHedge, tune.dataHedge, tune.responseIsolation, tune.applicationPipeline, tune.tripleDataHedge = true, true, true, true, true
	runCompactCarrierWithSkew(t, tune, 2<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}
