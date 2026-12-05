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
	tune.quietControlNotifications, tune.quietOnlyCombined, tune.interruptibleQuietNotifications = true, true, true
	tune.controlPipeline, tune.priorityReceiptIsolation, tune.setupOnControl = true, true, true
	tune.interactiveHedge, tune.dataHedge, tune.responseIsolation, tune.applicationPipeline, tune.tripleDataHedge = true, true, true, true, true
	runCompactCarrierWithSkew(t, tune, 2<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}

func TestRC3CombinedQuietFallback(t *testing.T) {
	now := time.Now()
	io := &compactSessionIO{tuning: compactTuning{quietOnlyCombined: true, controlPipeline: true, responseIsolation: true}, lanes: make([]compactIOLane, 16), writerBusy: make(map[int]compactWriterWork)}
	l := &compactApplicationLink{io: io}
	l.updateQuietPolicy(false, false, now)
	if !io.fastPolicy(io.tuning.controlPipeline) || io.responsePartition() != 6 {
		t.Fatal("quiet policy inactive")
	}
	io.claimPublicationWriter(0, compactWriterApplication, true)
	io.claimPublicationWriter(0, compactWriterProbe, true)
	l.updateQuietPolicy(false, true, now)
	if io.fastPolicy(io.tuning.controlPipeline) || io.responsePartition() != 4 || io.canShareControl(0) {
		t.Fatal("bulk did not restore original scheduler")
	}
	io.releasePublicationWriter(0, true)
	if io.writerBusy[0] == compactWriterIdle {
		t.Fatal("bulk transition prematurely unfenced two-tag writer")
	}
	io.releasePublicationWriter(0, true)
	if io.writerBusy[0] != compactWriterIdle {
		t.Fatal("existing job failed to drain")
	}
	l.updateQuietPolicy(false, false, now.Add(999*time.Millisecond))
	if io.quietFastPath {
		t.Fatal("bulk hysteresis missing")
	}
	l.updateQuietPolicy(false, false, now.Add(time.Second))
	if !io.quietFastPath {
		t.Fatal("quiet recovery missing")
	}
	l.updateQuietPolicy(true, false, now.Add(2*time.Second))
	if io.quietFastPath {
		t.Fatal("cellular fast path enabled")
	}
}

func TestRC3InterruptibleQuietRead(t *testing.T) {
	r := &compactAsyncReaders{io: &compactSessionIO{tuning: compactTuning{interruptibleQuietNotifications: true}}}
	a := r.setQuietRead(true)
	if a == nil || a != r.setQuietRead(true) {
		t.Fatal("quiet signal not retained")
	}
	select {
	case <-a:
		t.Fatal("quiet signal closed")
	default:
	}
	if r.setQuietRead(false) != nil {
		t.Fatal("bulk signal retained")
	}
	select {
	case <-a:
	default:
		t.Fatal("old notification reader not interrupted")
	}
	b := r.setQuietRead(true)
	if b == nil || b == a {
		t.Fatal("new quiet epoch reused old signal")
	}
	r.io.tuning.interruptibleQuietNotifications = false
	if r.setQuietRead(true) != nil {
		t.Fatal("disabled policy active")
	}
	select {
	case <-b:
	default:
		t.Fatal("disabled policy did not stop old epoch")
	}
}
