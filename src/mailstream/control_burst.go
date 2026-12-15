package mailstream

import "time"

// At 100 ms per APPEND, six independent short sends can occupy six
// writers for an entire round. Share one slot during a measured slow
// bulk epoch. An admission never extends the original cutoff.
const (
	controlBurst = 2 * time.Millisecond
	// At 40 ms a turn costs at least twenty times the maximum gather wait.
	// Even the quickest measured writers can serialize a whole packet train.
	burstServiceFloor = 20 * controlBurst
)

type controlTurn struct {
	session SessionID
	index   int
	until   time.Time
}

// Account lock held. The grant, session, slot and storage checks remain
// with normal admission. No delays on cold, fast or idle paths.
func (a *mailAccountState) burstCutoff(now time.Time) time.Time {
	l := a.link
	if l == nil || !l.adaptiveAccounts.Load() || a.controlWriter == nil || a.reclaiming.Load() ||
		len(a.controlWriter.interactiveTags) > 0 || len(a.interactive) > 0 || a.controlWriter.actorControlActive.Load() != 0 {
		return time.Time{}
	}
	bulk, at := l.recentFeedbackBulk(), a.controlServiceAt.Load()
	if bulk <= 0 || at <= 0 || time.Duration(a.controlServiceMean.Load()) < burstServiceFloor ||
		!rc35Fresh(time.Unix(0, bulk), now, 300*time.Millisecond) || !rc35Fresh(time.Unix(0, at), now, 3*time.Second) {
		return time.Time{}
	}
	return now.Add(controlBurst)
}

func (a *mailAccountState) waitBurst(work mailWork) {
	if work.burstUntil.IsZero() || len(a.interactive) >= 14 {
		return
	}
	left := time.Until(work.burstUntil)
	if left <= 0 {
		return
	}
	timer := time.NewTimer(min(left, controlBurst))
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-a.ctx.Done():
	case <-work.target.done:
	}
}

// Recheck the hint after taking the account lock. An ordinary feedback
// join is distinct from a short write that joins an open urgent batch.
func (a *mailAccountState) canJoinControlLocked(turn controlTurn, sharing bool) bool {
	if !sharing {
		return a.readyToJoinLocked()
	}
	p := a.controlWriter
	return turn.session == a.id && time.Now().Before(turn.until) && a.controlQueued > 0 &&
		len(a.interactive) < 14 && len(p.interactiveTags) == 0 && p.actorControlActive.Load() == 0 && !a.reclaiming.Load()
}
