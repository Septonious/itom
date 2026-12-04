package mailstream

import (
	"itom.local/mailstream/v160"
	"time"
)

// Worker-owned timestamps are transferred with the result. They are never
// mutated after publication to the session owner. No payload or secrets logged.
type compactAppendTiming struct {
	literalStart, literalEnd, tagEnd time.Time
	tagOK                            bool
	phase                            string
	pipe, reservation                uint64
}
type compactProbePublication struct {
	token, record uint64
	kind          string
	started       time.Time
	timing        compactAppendTiming
}

var compactTraceOrigin = time.Now()

var compactPublicationClasses = [compactClassCount]string{
	compactControlClass: "control", compactSetupClass: "setup_data", compactBulkClass: "bulk_data",
	compactEstablishedClass: "established_data", compactFeedbackClass: "stream_credit",
}

func compactProbeKind(kind v160.Kind) string {
	switch kind {
	case v160.Ping:
		return "session_ping"
	case v160.Pong:
		return "session_pong"
	case v160.AccountPing:
		return "account_ping"
	case v160.AccountPong:
		return "account_pong"
	default:
		return "unknown"
	}
}

// Probe events have a separate bounded ring: bulk record sampling cannot
// overwrite them. Monotonic times are comparable only within one process.
func (s *compactSessionIO) traceProbe(lane int, token, record uint64, kind, stage string, at time.Time, d time.Duration) {
	if at.IsZero() {
		return
	}
	event := CompactTraceEvent{Account: s.lanes[lane].writer.id, Lane: lane, ID: token, Record: record, ProbeKind: kind, Stage: stage, AtUS: at.UnixMicro(), MonoUS: at.Sub(compactTraceOrigin).Microseconds(), ElapsedUS: d.Microseconds()}
	if stage == "wait_application_append" {
		event.WriterClass = compactPublicationClasses[s.lanes[lane].publicationClass]
	}
	s.probeEvents.add(event)
}
func (s *compactSessionIO) traceAppendTiming(lane int, token, record uint64, kind string, start time.Time, t compactAppendTiming) {
	s.traceProbe(lane, token, record, kind, "worker_start", start, 0)
	s.traceProbe(lane, token, record, kind, "literal_start", t.literalStart, 0)
	if !t.literalEnd.IsZero() {
		s.traceProbe(lane, token, record, kind, "literal_end", t.literalEnd, t.literalEnd.Sub(t.literalStart))
	}
	if !t.tagEnd.IsZero() {
		stage := "tag_error"
		if t.tagOK {
			stage = "tag_ok"
		}
		s.traceProbe(lane, token, record, kind, stage, t.tagEnd, t.tagEnd.Sub(t.literalEnd))
	}
}
