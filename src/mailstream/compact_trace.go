package mailstream

import (
	"errors"
	"sync/atomic"
	"time"
)

// Cumulative bounded telemetry; snapshots are best effort, not a ledger.
var compactTraceBounds = [...]uint64{250, 1000, 4000, 10000, 25000, 50000, 100000, 200000, 500000, 1000000, 5000000}

type compactTraceStat struct {
	n, failures, bytes, items, total, max atomic.Uint64
	hist                                  [12]atomic.Uint64
}
type CompactTraceStat struct {
	Count     uint64     `json:"n"`
	Failures  uint64     `json:"err"`
	Bytes     uint64     `json:"bytes"`
	Items     uint64     `json:"items"`
	TotalUS   uint64     `json:"sum_us"`
	MaxUS     uint64     `json:"max_us"`
	Histogram [12]uint64 `json:"hist"`
}

func (s *compactTraceStat) observe(d time.Duration, bytes, items int, failed bool) {
	us := uint64(max(0, d.Microseconds()))
	s.n.Add(1)
	s.bytes.Add(uint64(max(0, bytes)))
	s.items.Add(uint64(max(0, items)))
	s.total.Add(us)
	if failed {
		s.failures.Add(1)
	}
	for old := s.max.Load(); us > old && !s.max.CompareAndSwap(old, us); old = s.max.Load() {
	}
	i := 0
	for i < len(compactTraceBounds) && us > compactTraceBounds[i] {
		i++
	}
	s.hist[i].Add(1)
}
func (s *compactTraceStat) snapshot() CompactTraceStat {
	r := CompactTraceStat{Count: s.n.Load(), Failures: s.failures.Load(), Bytes: s.bytes.Load(), Items: s.items.Load(), TotalUS: s.total.Load(), MaxUS: s.max.Load()}
	for i := range r.Histogram {
		r.Histogram[i] = s.hist[i].Load()
	}
	return r
}

type compactMailboxTrace struct {
	writes                                                                                                                                compactWriteTrace
	connect, list, lock, encode, reserve, literal, appendTag, confirm, selectBox, noop, fetch, fetchEmpty, decode, create, delete, status compactTraceStat
	idleEnter, idleAudit, idleNotify, idleWatchdog, idleInterrupt, idleDoneSend, idleDoneWaitEmpty, idleDoneWaitAfterFetch                compactTraceStat
}

func (m *compactMailboxTrace) snapshot() map[string]CompactTraceStat {
	r := map[string]CompactTraceStat{}
	for k, s := range map[string]*compactTraceStat{"connect": &m.connect, "bootstrap_list": &m.list, "lock": &m.lock, "encode": &m.encode, "reserve": &m.reserve, "append_literal": &m.literal, "append_tag": &m.appendTag, "confirm": &m.confirm, "select": &m.selectBox, "noop": &m.noop, "fetch": &m.fetch, "empty_read": &m.fetchEmpty, "decode": &m.decode, "create": &m.create, "delete": &m.delete, "status": &m.status, "idle_enter": &m.idleEnter, "idle_audit_overlap": &m.idleAudit, "idle_notify": &m.idleNotify, "idle_watchdog": &m.idleWatchdog, "idle_interrupt": &m.idleInterrupt, "idle_done_send": &m.idleDoneSend, "idle_done_wait_empty": &m.idleDoneWaitEmpty, "idle_done_wait_after_fetch": &m.idleDoneWaitAfterFetch} {
		if v := s.snapshot(); v.Count > 0 {
			r[k] = v
		}
	}
	return r
}

type compactLaneTrace struct {
	queue, publish, receipt, apply, rotatePrepare, rotateMarker, rotateCleanup, probe compactTraceStat
	repairs, earlyReceipts                                                            uint64
}
type CompactLaneTrace struct {
	WriteFailures     []CompactWriteFailure       `json:"write_failures,omitempty"`
	WriteFailureCount uint64                      `json:"write_failure_count,omitempty"`
	Account           string                      `json:"account"`
	Class             string                      `json:"class"`
	Writer            map[string]CompactTraceStat `json:"writer"`
	Reader            map[string]CompactTraceStat `json:"reader"`
	Scheduler         map[string]CompactTraceStat `json:"scheduler"`
	Repairs           uint64                      `json:"repairs"`
	EarlyReceipts     uint64                      `json:"early_receipts"`
	Sent              uint64                      `json:"sent_bytes"`
	Delivered         uint64                      `json:"delivered_bytes"`
	Received          uint64                      `json:"received_payload_bytes"`
	Flight            int                         `json:"flight_bytes"`
	Slot              uint8                       `json:"slot"`
	Cursor            int                         `json:"cursor"`
	Busy              bool                        `json:"busy"`
}
type CompactTraceSnapshot struct {
	Roster               *CompactRosterTrace       `json:"roster,omitempty"`
	DirectionWindows     []CompactDirectionWindow  `json:"direction_windows,omitempty"`
	DirectionWindowCount uint64                    `json:"direction_window_count,omitempty"`
	BufferedBulkBytes    int64                     `json:"bulk_channel_bytes"`
	BulkWorkers          int                       `json:"bulk_worker_limit"`
	PeerConsumedBytes    uint64                    `json:"peer_consumed_bytes"`
	Schema               int                       `json:"schema"`
	ProbeEvents          []CompactTraceEvent       `json:"probe_events"`
	ProbeEventCount      uint64                    `json:"probe_event_count"`
	Tuning               map[string]any            `json:"tuning"`
	Session              string                    `json:"session"`
	Side                 string                    `json:"side"`
	SampledAtUS          int64                     `json:"sampled_at_us"`
	Bounds               [11]uint64                `json:"hist_upper_us"`
	Queue                [compactClassCount]int    `json:"queue_depth"`
	Rejected             [compactClassCount]uint64 `json:"queue_rejected"`
	Pending              int                       `json:"pending"`
	Publishing           int                       `json:"publishing"`
	Receipts             int                       `json:"receipts"`
	SlotAcks             int                       `json:"slot_acks"`
	Lanes                []CompactLaneTrace        `json:"lanes"`
	Events               []CompactTraceEvent       `json:"events"`
	EventCount           uint64                    `json:"event_count"`
}

func (l *compactApplicationLink) traceSnapshot() *CompactTraceSnapshot {
	s := l.io
	r := &CompactTraceSnapshot{Schema: 3, BufferedBulkBytes: l.bufferedBulk.Load(), BulkWorkers: l.capacity.limit, PeerConsumedBytes: l.capacity.consumed, Session: s.candidate.lease.Key.Session.String(), Side: "server", SampledAtUS: time.Now().UnixMicro(), Bounds: compactTraceBounds, Pending: len(s.pending), Publishing: len(s.publishing), Receipts: len(s.receipts), SlotAcks: len(s.acks)}
	r.DirectionWindows = l.directionWindows.snapshot()
	r.DirectionWindowCount = l.directionWindows.count
	if s.roster != nil {
		x := s.roster.trace
		x.Configured, x.Granted, x.RequestedMaximum, x.NegotiatedMaximum = len(s.roster.configs), len(s.grant), s.candidate.requestedMax, s.roster.maximum
		x.Epoch, x.Pending, x.Opening = s.roster.epoch, s.roster.pending, s.roster.opening
		x.RemoteDemandActive = time.Now().Before(s.roster.remoteDemandUntil)
		r.Roster = &x
	}
	if s.candidate.owner.client {
		r.Side = "client"
	}
	for i := range l.work {
		r.Queue[i] = len(l.work[i])
		r.Rejected[i] = l.traceRejected[i].Load()
	}
	for i := range s.lanes {
		p := &s.lanes[i]
		t := p.trace
		class := "control"
		if i%2 == 1 {
			class = "data"
		}
		x := CompactLaneTrace{Account: p.writer.id, Class: class, Writer: p.writer.trace.snapshot(), Reader: p.reader.trace.snapshot(), Scheduler: map[string]CompactTraceStat{}, Repairs: t.repairs, EarlyReceipts: t.earlyReceipts, Sent: p.sent, Delivered: p.delivered, Received: p.received, Flight: p.flight, Slot: p.out.Folder.Slot, Cursor: len(p.in.uids), Busy: s.writerBusy[i] != compactWriterIdle}
		x.WriteFailures, x.WriteFailureCount = p.writer.trace.writes.snapshot()
		for k, v := range map[string]*compactTraceStat{"queue": &t.queue, "publication": &t.publish, "receipt": &t.receipt, "apply": &t.apply, "rotate_prepare": &t.rotatePrepare, "rotate_marker": &t.rotateMarker, "rotate_cleanup": &t.rotateCleanup, "probe": &t.probe} {
			if a := v.snapshot(); a.Count > 0 {
				x.Scheduler[k] = a
			}
		}
		r.Lanes = append(r.Lanes, x)
	}
	r.Events = s.traceEvents.snapshot()
	r.EventCount = s.traceEvents.count
	r.ProbeEvents, r.ProbeEventCount = s.probeEvents.snapshot(), s.probeEvents.count
	r.Tuning = map[string]any{"feedback_piggyback": s.tuning.feedbackPiggyback, "feedback_coalesce_us": s.tuning.feedbackCoalesce.Microseconds(), "bulk_coalesce_us": s.tuning.bulkCoalesce.Microseconds(), "feedback_paths": max(1, s.tuning.feedbackPaths), "batch_ledger": s.tuning.batchLedger, "control_poll_backoff_us": s.tuning.pollControlBackoff.Microseconds(), "data_poll_backoff_us": s.tuning.pollDataBackoff.Microseconds(), "quiet_control_notifications": s.tuning.quietControlNotifications, "audited_quiet_notifications": s.tuning.auditedQuietNotifications, "quiet_only_combined": s.tuning.quietOnlyCombined, "interruptible_quiet_notifications": s.tuning.interruptibleQuietNotifications, "control_pipeline": s.tuning.controlPipeline, "receipt_pipeline": s.tuning.receiptPipeline, "hedge_account_isolation": s.tuning.hedgeAccountIsolation}
	return r
}
func compactTraceReadFailure(err error) bool {
	return err != nil && !errors.Is(err, errCompactNotYetPublished) && !definitelyAbsent(err)
}

// Sample immutable record IDs and all pinned probes. Timestamps are local wall
// clock for joining traces; elapsed durations use monotonic time on each peer.
// Event index permits deduplication and detection of ring overwrite.
type CompactTraceEvent struct {
	Index       uint64 `json:"index"`
	Account     string `json:"account"`
	Lane        int    `json:"lane"`
	ID          uint64 `json:"id"`
	Stage       string `json:"stage"`
	AtUS        int64  `json:"at_us"`
	ElapsedUS   int64  `json:"elapsed_us,omitempty"`
	ProbeKind   string `json:"probe_kind,omitempty"`
	WriterClass string `json:"writer_class,omitempty"`
	Record      uint64 `json:"record,omitempty"`
	MonoUS      int64  `json:"mono_us,omitempty"`
}
type compactTraceRing struct {
	events [256]CompactTraceEvent
	count  uint64
}

func (r *compactTraceRing) add(e CompactTraceEvent) {
	r.count++
	e.Index = r.count
	r.events[(r.count-1)%uint64(len(r.events))] = e
}
func (r *compactTraceRing) snapshot() []CompactTraceEvent {
	n := min(r.count, uint64(len(r.events)))
	out := make([]CompactTraceEvent, 0, n)
	for i := r.count - n; i < r.count; i++ {
		out = append(out, r.events[i%uint64(len(r.events))])
	}
	return out
}
func (s *compactSessionIO) traceRecord(lane int, id uint64, stage string, at time.Time, d time.Duration) {
	if id%128 == 0 {
		s.traceEvent(lane, id, stage, at, d)
	}
}
func (s *compactSessionIO) traceEvent(lane int, id uint64, stage string, at time.Time, d time.Duration) {
	s.traceEvents.add(CompactTraceEvent{Account: s.lanes[lane].writer.id, Lane: lane, ID: id, Stage: stage, AtUS: at.UnixMicro(), ElapsedUS: d.Microseconds()})
}
