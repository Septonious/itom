package mailstream

import (
	"context"
	"errors"
	"time"

	"itom.local/mailstream/v160"
)

// RC16 field-era mechanism: publish the same immutable authenticated small
// record through an independent ready account. Never duplicate a bulk record,
// receipt, pinned probe, grant or rotation. The primary owns logical flight;
// physical storage is separately reserved by the ordinary APPEND owner.
// This experiment is off by default and cannot spend cellular capacity.
func (l *compactApplicationLink) tryInteractiveHedge(ctx context.Context, j *compactPublishJob) error {
	if !l.io.fastPolicy(l.io.tuning.interactiveHedge) || l.capacity.cellular || l.io.asyncControl == nil || j.recovery || len(j.active) != 1 || len(l.io.lanes) < 8 || l.hedgeInFlight >= 1 {
		return nil
	}
	w := j.active[0]
	if !hedgeEligible(w) || l.io.pending[w.seq].hedged || l.io.fastPolicy(l.io.tuning.priorityReceiptIsolation) && w.kind != frameData && w.kind != frameOpen && w.kind != frameOpenOK {
		return nil
	}
	if l.io.fastPolicy(l.io.tuning.dataHedge) && (w.kind != frameData || j.lane%2 != 0 || len(encodeMail(j.body)) > 4096) {
		return nil
	}
	maxCopies := 1
	interval := 20 * time.Millisecond
	if l.io.fastPolicy(l.io.tuning.dataHedge) && l.io.fastPolicy(l.io.tuning.tripleDataHedge) {
		maxCopies = 2
		interval = 100 * time.Millisecond
	}
	now := time.Now()
	// Match the historical quiet-only policy. No duplicate control writes
	// during an active bulk burst in either direction, including recovery.
	if now.Sub(l.lastHedge) < interval || now.Sub(l.lastBulkActivity) < time.Second || l.bufferedBulk.Load() > 0 {
		return nil
	}
	// Always leave two spare ready CONTROL roles for ordinary credit and
	// pinned probes. Do not warm a new folder or wait for a busy writer.
	busy := make(map[int]bool)
	// A queued pinned probe or reply has priority over speculation.
	protected := make(map[int]bool)
	for _, q := range l.probes.waiting {
		protected[q.lane] = true
	}
	for _, q := range l.probes.deferred {
		for i := 0; i < len(l.io.lanes); i += 2 {
			if l.io.lanes[i].writer.id == q.account {
				protected[i] = true
			}
		}
	}
	for _, q := range l.probes.replies {
		protected[q.lane] = true
	}
	// Cross-role speculation uses an independently warmed DATA mailbox on a
	// different physical account. It cannot consume a pinned CONTROL writer.
	class := 0
	if l.io.fastPolicy(l.io.tuning.dataHedge) {
		class = 1
	}
	free := 0
	for i := class; i < len(l.io.lanes); i += 2 {
		lane := &l.io.lanes[i]
		blockedAccount := protected[i]
		if l.io.fastPolicy(l.io.tuning.hedgeAccountIsolation) && i%2 == 1 {
			// Role sockets share a physical provider account. A DATA copy
			// must not borrow the account of a pending CONTROL publication,
			// even though its independent DATA socket is currently idle.
			control := i - 1
			blockedAccount = protected[control] || l.io.writerBusy[control] != compactWriterIdle || l.io.lanes[control].transition != nil
		}
		if blockedAccount || i/2 == j.lane/2 || lane.standby || l.io.writerBusy[i] != compactWriterIdle || lane.out.Generation == 0 || lane.transition != nil {
			busy[i] = true
			continue
		}
		free++
	}
	for copies := 0; copies < maxCopies && free >= 3; copies++ {
		lane, err := l.io.chooseExcept(ctx, class, false, busy, true)
		if errors.Is(err, v160.ErrCapacity) {
			break
		}
		if err != nil {
			return err
		}
		err = l.io.asyncControl.submitClass(ctx, lane, w.wire, false, compactWriterHedge, func(e error) error {
			l.hedgeInFlight--
			if e == nil {
				l.io.lanes[lane].sent += uint64(len(w.wire))
				l.io.lanes[lane].ambiguousSent += uint64(len(w.wire))
				l.io.traceRecord(lane, w.seq, "hedge_confirmed", time.Now(), 0)
			}
			return nil
		})
		if errors.Is(err, v160.ErrCapacity) {
			break
		}
		if err != nil {
			return err
		}
		busy[lane] = true
		free--
		l.lastHedge = now
		l.hedgeInFlight++
		active := l.io.publishing[w.seq]
		active.hedged = true
		l.io.publishing[w.seq] = active
		pending := l.io.pending[w.seq]
		pending.hedged = true
		l.io.pending[w.seq] = pending
		l.io.traceRecord(lane, w.seq, "hedge_submitted", now, 0)
	}
	return nil
}

func hedgeEligible(w compactApplicationWork) bool {
	if w.class == compactBulkClass || w.class == compactFeedbackClass || len(w.wire) > compactShortPayload+256 {
		return false
	}
	switch w.kind {
	case frameData, frameOpen, frameOpenOK, framePing, framePong:
		return true
	}
	return false
}
