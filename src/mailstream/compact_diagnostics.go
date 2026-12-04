package mailstream

import (
	"context"
	"time"

	"itom.local/mailstream/v160"
)

// Only the session owner reads mutable lane state. Frontend snapshots are immutable.
func compactRoleReady(m *compactMailbox) bool {
	if m == nil {
		return false
	}
	return compactPipeReady(m.currentPipe())
}

func compactPipeReady(pipe *mailPipe) bool {
	if pipe.invalid.Load() {
		return false
	}
	select {
	case <-pipe.done:
		return false
	case <-pipe.client.Closed():
		return false
	default:
		return true
	}
}

func (l *compactApplicationLink) updateSnapshot() {
	now := time.Now()
	if !l.snapshotAt.IsZero() && now.Sub(l.snapshotAt) < 200*time.Millisecond {
		return
	}
	l.snapshotAt = now
	s := MailSnapshot{Accounts: len(l.io.grant), AllocatedAccounts: len(l.io.grant), GrantNegotiated: true, Durable: true}
	for i := 0; i < len(l.io.lanes); i += 2 {
		c, d := &l.io.lanes[i], &l.io.lanes[i+1]
		controlReader := c.reader.currentPipe()
		row := MailAccountSnapshot{Account: c.writer.id, Allocated: true, PeerActive: true, Stage: "ready", Ready: compactPipeReady(controlReader), Writer: compactRoleReady(d.writer), ControlWriter: compactRoleReady(c.writer), Data: compactRoleReady(d.reader), ControlMessageLimit: v160.ControlUp.Capacity(), ControlRecoveryReserve: v160.ControlUp.Capacity() - v160.ControlUp.OrdinaryLimit(), PeerVerified: c.in.validity != 0 && d.in.validity != 0, BulkInFlightMIMEBytes: int64(d.flight), RTTMillis: c.probeRTT.Milliseconds(), RTTFresh: !c.probeAt.IsZero() && now.Sub(c.probeAt) < 10*time.Second, BulkReceiptMeanUS: d.receiptRTT.Microseconds(), BulkReceiptFresh: d.receiptRTT > 0}
		// The production reader already polls with NOOP. Time that command
		// on this socket generation without introducing another probe.
		if sampledAt := controlReader.latencyAt.Load(); sampledAt != 0 {
			row.IMAPLatencyMillis = measuredMillis(time.Duration(controlReader.latency.Load()))
			row.IMAPLatencyFresh = row.Ready && now.Sub(time.Unix(0, sampledAt)) < 10*time.Second
		}
		if l.io.candidate.owner.client {
			row.UploadBytes = c.deliveredPayload + d.deliveredPayload
			row.DownloadBytes = c.received + d.received
		} else {
			row.DownloadBytes = c.deliveredPayload + d.deliveredPayload
			row.UploadBytes = c.received + d.received
		}
		if row.Ready {
			s.Ready++
		}
		if row.Writer {
			s.Writers++
		}
		if row.ControlWriter {
			s.ControlWriters++
		}
		if row.Data {
			s.Data++
		}
		if !row.Ready || !row.Writer || !row.ControlWriter || !row.Data {
			row.Stage = "failed"
			row.Failure = "CARRIER_CLOSED"
			s.Failed++
		}
		for _, lane := range []*compactIOLane{c, d} {
			if lane.out.Generation == 0 {
				continue
			}
			u, e := lane.writer.registry.Usage(lane.out)
			if e != nil {
				continue
			}
			row.RetainedBytes += u.Bytes
			if lane == c {
				row.ControlMessageReservations = uint64(u.Messages)
				row.ControlBackpressure = u.Messages >= v160.ControlUp.OrdinaryLimit()
				row.ControlOutgoingBytes = u.Bytes
			}
		}
		s.RetainedBytes += row.RetainedBytes
		s.Lines = append(s.Lines, row)
	}
	if now.Sub(l.traceAt) >= time.Second {
		l.lastTrace.Store(l.traceSnapshot())
		l.traceAt = now
	}
	l.snapshot.Store(&s)
}

func (c *CompactConnection) Snapshot() MailSnapshot {
	s := MailSnapshot{}
	if l, ok := c.Session.link.(*compactApplicationLink); ok {
		if p := l.snapshot.Load(); p != nil {
			s = *p
			s.Lines = append([]MailAccountSnapshot(nil), p.Lines...)
		}
	}
	s.Accounts = len(c.configured)
	s.RecoveredBytes = c.io.candidate.owner.registry.RecoveredBytes()
	existing := make(map[string]bool, len(s.Lines))
	for _, row := range s.Lines {
		existing[row.Account] = true
	}
	for _, id := range c.configured {
		if !existing[id] {
			s.Lines = append(s.Lines, MailAccountSnapshot{Account: id, Stage: "unallocated"})
		}
	}
	select {
	case <-c.Session.Done():
		s.Ready, s.Writers, s.ControlWriters, s.Data = 0, 0, 0, 0
		for i := range s.Lines {
			r := &s.Lines[i]
			r.Ready, r.Writer, r.ControlWriter, r.Data = false, false, false, false
			r.RTTFresh, r.IMAPLatencyFresh = false, false
			if r.Allocated {
				r.Stage = "closed"
			}
		}
	default:
	}
	return s
}

func (c *CompactConnection) Events() []MailEvent { return nil }

// TraceSnapshot returns immutable diagnostic data, separately from UI snapshots.
func (c *CompactConnection) TraceSnapshot() *CompactTraceSnapshot {
	if l, ok := c.Session.link.(*compactApplicationLink); ok {
		return l.lastTrace.Load()
	}
	return nil
}

// WaitFinalTrace waits for publication workers to finish before exporting terminal evidence.
func (c *CompactConnection) WaitFinalTrace(ctx context.Context) bool {
	if l, ok := c.Session.link.(*compactApplicationLink); ok {
		select {
		case <-l.finishedRun:
			return true
		case <-ctx.Done():
			return c.FinalTraceReady()
		}
	}
	return true
}

// FinalTraceReady prevents exporting a pre-failure sample as final.
func (c *CompactConnection) FinalTraceReady() bool {
	if l, ok := c.Session.link.(*compactApplicationLink); ok {
		select {
		case <-l.finishedRun:
			return true
		default:
			return false
		}
	}
	return true
}
