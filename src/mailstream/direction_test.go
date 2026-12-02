package mailstream

import (
	"itom.local/mailstream/v160"
	"testing"
	"time"
)

func TestDirectionAdmission(t *testing.T) {
	now := time.Now()
	d := directionCapacity{limit: 2, maximum: 4}
	d.update(now, 0, false)
	step := func(total uint64, demand bool, delay time.Duration) {
		now = now.Add(time.Second)
		d.observeDelay(delay)
		d.update(now, total, demand)
	}
	step(1000, false, 100*time.Millisecond)
	if d.limit != 2 {
		t.Fatal("idle growth")
	}
	step(2000, true, 120*time.Millisecond)
	if d.limit != 3 || !d.trial {
		t.Fatal("no capacity trial")
	}
	step(3500, true, 126*time.Millisecond)
	if d.limit != 3 || d.trial {
		t.Fatal("healthy trial dropped")
	}
	step(5000, true, 120*time.Millisecond)
	step(7000, true, 260*time.Millisecond)
	if d.limit != 3 || d.trial {
		t.Fatal("retained trial with excessive delay")
	}
	step(7000, true, 0)
	if d.limit != 3 {
		t.Fatal("one delayed credit window reduced capacity")
	}
	step(7000, true, 0)
	if d.limit != 2 {
		t.Fatal("stalled worker admission")
	}
}
func TestNewTransportTLSIMAPDuplex(t *testing.T) {
	tune := compactDefaultTuning()
	tune.useCurrentRuntime = true
	runCompactCarrier(t, tune, 1<<20, 2*time.Millisecond, true, 3, "duplex")
}

func TestDirectionMeasuresWaitingBytesAcrossBurstAndIdle(t *testing.T) {
	l := &compactApplicationLink{}
	w := &compactAsyncWriters{link: l, batches: map[int][]compactApplicationWork{
		1: {{wire: make([]byte, 256<<10)}},
	}}
	if n := w.waitingBytes(nil); n != 0 {
		t.Fatalf("already publishing %d bytes counted as backlog", n)
	}
	work := compactApplicationWork{wire: make([]byte, 16<<10)}
	l.bufferedBulk.Store(64 << 10)
	w.retry = [][]compactApplicationWork{{work}}
	w.held = []compactApplicationWork{work}
	if n := w.waitingBytes(&work); n < (112<<10) || n > (112<<10)+32 {
		t.Fatalf("lost buffered work: %d", n)
	}
	l.bufferedBulk.Store(0)
	w.retry = nil
	w.held = nil
	if n := w.waitingBytes(nil); n != 0 {
		t.Fatalf("idle retained backlog: %d", n)
	}
}

func TestShortDataControlLaneBounds(t *testing.T) {
	s := &compactSessionIO{}
	accept := func([]v160.Frame) error { return nil }
	packet := v160.Frame{Kind: v160.Data, Stream: 1, Payload: make([]byte, compactShortPayload)}
	if err := s.apply(0, []v160.Frame{packet}, accept); err != nil {
		t.Fatal(err)
	}
	packet.Payload = append(packet.Payload, 0)
	if err := s.apply(0, []v160.Frame{packet}, accept); err == nil {
		t.Fatal("oversized control publication accepted")
	}
	packet.Payload = packet.Payload[:1]
	if err := s.apply(0, []v160.Frame{packet, packet}, accept); err == nil {
		t.Fatal("bulk batch accepted as interactive")
	}
}
