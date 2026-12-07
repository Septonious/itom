package mailstream

import (
	"testing"
	"time"
)

func TestRC11ProbeStageIdentityAndBoundedDrain(t *testing.T) {
	l := &IMAPLink{receivedRoutes: map[receivedRoute]string{}}
	id := SessionID{3}
	f := frame{kind: frameAccountPing, offset: 17, data: []byte("first")}
	l.trackProbe(id, 9, f)
	l.probePublication(header(sealed, id, 8), ProbeStage{Stage: "admitted_control", Success: true}) // unknown ciphertext
	l.probePublication(header(sealed, id, 9), ProbeStage{Stage: "admitted_control", Account: "first", Connection: 5, AtUS: 123, Success: true})
	l.noteWithArrival("received", "first", header(sealed, id, 9), 0, true, controlArrival{connection: 7, fetchUS: 100, observedUS: 120})
	l.noteWithArrival("received", "second", header(sealed, id, 9), 0, true, controlArrival{connection: 8, fetchUS: 110, observedUS: 130})
	l.probeReceived(id, 9, f)
	stages, dropped := l.DrainProbeStages()
	if dropped != 0 || len(stages) != 3 {
		t.Fatalf("unexpected stages %v drops=%d", stages, dropped)
	}
	if stages[1].Token != 17 || stages[1].Sequence != 9 || stages[1].Kind != "pinned_ping" || stages[1].Account != "first" {
		t.Fatalf("bad outgoing metadata %v", stages[1])
	}
	if stages[2].Connection != 7 || stages[2].ObservedUS != 120 || stages[2].FetchStartedUS != 100 {
		t.Fatalf("first physical observation overwritten %v", stages[2])
	}
	for n := 0; n < probeIdentityCapacity+1; n++ {
		l.trackProbe(id, uint64(10+n), frame{kind: framePing, offset: uint64(n + 1)})
	}
	l.probeTrace.mu.Lock()
	size := len(l.probeTrace.outgoing)
	_, old := l.probeTrace.outgoing[receivedRoute{id, 9}]
	l.probeTrace.mu.Unlock()
	if size != probeIdentityCapacity || old {
		t.Fatalf("identity retention not bounded: %d old=%v", size, old)
	}
	for n := 0; n < probeStageCapacity; n++ {
		l.probePublication(header(sealed, id, uint64(10+probeIdentityCapacity)), ProbeStage{Stage: "append_tagged", AtUS: time.Now().UnixMicro(), Success: true})
	}
	stages, dropped = l.DrainProbeStages()
	if len(stages) != probeStageCapacity || dropped == 0 {
		t.Fatalf("stage capacity: %d/%d", len(stages), dropped)
	}
	stages, dropped = l.DrainProbeStages()
	if len(stages) != 0 || dropped != 0 {
		t.Fatal("drain did not reset")
	}
}

func TestRC11ProbeCaptureOwnsMetadataAfterWorkReuse(t *testing.T) {
	l := &IMAPLink{}
	id := SessionID{5}
	l.trackProbe(id, 1, frame{kind: framePing, offset: 77})
	packet := header(sealed, id, 1)
	sample, ok := l.captureProbePublication(packet, ProbeStage{Account: "first", QueuedUS: 42, Connection: 6})
	if !ok {
		t.Fatal("probe not captured")
	}
	copy(packet, header(sealed, id, 2))
	for n := 0; n < probeIdentityCapacity; n++ {
		l.trackProbe(id, uint64(n+2), frame{kind: framePong, offset: uint64(n)})
	}
	l.DrainProbeStages()
	sample.Stage, sample.Success = "append_tagged", true
	l.recordProbePublication(sample)
	events, drops := l.DrainProbeStages()
	if drops != 0 || len(events) != 1 || events[0].Sequence != 1 || events[0].Token != 77 || events[0].Kind != "adaptive_ping" || events[0].Account != "first" || events[0].QueuedUS != 42 || events[0].Connection != 6 {
		t.Fatalf("captured metadata changed: %v drops=%d", events, drops)
	}
}
