package mailstream

import (
	"sync"
	"time"
)

// ProbeStage contains only authenticated probe identity and local transport
// metadata. No mail address, endpoint credentials, plaintext or payload.
// Wall timestamps correlate endpoints when their clocks are synchronized;
// local elapsed durations do not depend on remote clock offset.
type ProbeStage struct {
	Session         SessionID `json:"session"`
	Sequence        uint64    `json:"sequence"`
	Token           uint64    `json:"token"`
	Kind            string    `json:"kind"`
	Stage           string    `json:"stage"`
	Account         string    `json:"account,omitempty"`
	Connection      uint64    `json:"connection,omitempty"`
	AtUS            int64     `json:"at_us"`
	QueuedUS        int64     `json:"queued_us,omitempty"`
	TagAcquiredUS   int64     `json:"tag_acquired_us,omitempty"`
	AppendStartedUS int64     `json:"append_started_us,omitempty"`
	LiteralDoneUS   int64     `json:"literal_done_us,omitempty"`
	FetchStartedUS  int64     `json:"fetch_started_us,omitempty"`
	ObservedUS      int64     `json:"observed_us,omitempty"`
	BatchRecords    int       `json:"batch_records,omitempty"`
	Success         bool      `json:"success"`
}

const probeStageCapacity = 512
const probeIdentityCapacity = 256

type probeTraceState struct {
	mu       sync.Mutex
	outgoing map[receivedRoute]ProbeStage
	keys     [probeIdentityCapacity]receivedRoute
	next     int
	events   []ProbeStage
	dropped  uint64
}

type controlArrival struct {
	key                 receivedRoute
	account             string
	connection          uint64
	fetchUS, observedUS int64
}

func probeKind(kind byte) string {
	switch kind {
	case framePing:
		return "adaptive_ping"
	case framePong:
		return "adaptive_pong"
	case frameAccountPing:
		return "pinned_ping"
	case frameAccountPong:
		return "pinned_pong"
	}
	return ""
}

func (t *probeTraceState) addLocked(e ProbeStage) {
	if len(t.events) == probeStageCapacity {
		t.dropped++
		return
	}
	t.events = append(t.events, e)
}
func (l *IMAPLink) trackProbe(id SessionID, sequence uint64, f frame) {
	kind := probeKind(f.kind)
	if kind == "" {
		return
	}
	e := ProbeStage{Session: id, Sequence: sequence, Token: f.offset, Kind: kind, Stage: "sealed", AtUS: time.Now().UnixMicro(), Success: true}
	t := &l.probeTrace
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.outgoing == nil {
		t.outgoing = make(map[receivedRoute]ProbeStage, probeIdentityCapacity)
	}
	key := receivedRoute{id, sequence}
	if _, ok := t.outgoing[key]; !ok {
		if len(t.outgoing) == probeIdentityCapacity {
			delete(t.outgoing, t.keys[t.next])
		}
		t.keys[t.next] = key
		t.next = (t.next + 1) % len(t.keys)
	}
	t.outgoing[key] = e
	t.addLocked(e)
}

// Record only known probes; the small length filter keeps bulk and most
// application data off this diagnostic lock. Unknown frames are ignored.
func (l *IMAPLink) captureProbePublication(packet []byte, sample ProbeStage) (ProbeStage, bool) {
	if len(packet) > 256 {
		return ProbeStage{}, false
	}
	kind, id, seq, err := parseHeader(packet)
	if err != nil || kind != sealed {
		return ProbeStage{}, false
	}
	t := &l.probeTrace
	t.mu.Lock()
	known, ok := t.outgoing[receivedRoute{id, seq}]
	t.mu.Unlock()
	if !ok {
		return ProbeStage{}, false
	}
	sample.Session, sample.Sequence, sample.Token, sample.Kind = id, seq, known.Token, known.Kind
	return sample, true
}

func (l *IMAPLink) recordProbePublication(sample ProbeStage) {
	t := &l.probeTrace
	t.mu.Lock()
	t.addLocked(sample)
	t.mu.Unlock()
}

func (l *IMAPLink) probePublication(packet []byte, sample ProbeStage) {
	if captured, ok := l.captureProbePublication(packet, sample); ok {
		l.recordProbePublication(captured)
	}
}

func (l *IMAPLink) probeReceived(id SessionID, seq uint64, f frame) {
	kind := probeKind(f.kind)
	if kind == "" {
		return
	}
	key := receivedRoute{id, seq}
	l.mu.Lock()
	arrival := l.controlArrivals[seq%replaySlots]
	l.mu.Unlock()
	e := ProbeStage{Session: id, Sequence: seq, Token: f.offset, Kind: kind, Stage: "authenticated_receive", AtUS: time.Now().UnixMicro(), Success: true}
	if arrival.key == key {
		e.Account, e.Connection, e.FetchStartedUS, e.ObservedUS = arrival.account, arrival.connection, arrival.fetchUS, arrival.observedUS
	}
	t := &l.probeTrace
	t.mu.Lock()
	t.addLocked(e)
	t.mu.Unlock()
}

// DrainProbeStages is called by the existing periodic trace writer, not the
// packet path. A full ring reports explicit drops rather than unbounded memory.
func (l *IMAPLink) DrainProbeStages() ([]ProbeStage, uint64) {
	t := &l.probeTrace
	t.mu.Lock()
	defer t.mu.Unlock()
	events, dropped := t.events, t.dropped
	t.events = nil
	t.dropped = 0
	return events, dropped
}
