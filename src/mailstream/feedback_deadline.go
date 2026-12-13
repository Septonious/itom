package mailstream

import "time"

// The router groups bulk feedback for 12-24 ms. A publisher that flushes
// after 2 ms can split one such group into several serial APPENDs. Spend
// the remainder of one routing interval only when measured APPEND service
// is at least 50 ms. Urgent work preempts this timer.
func (a *mailAccountState) feedbackWait(first mailWork, now time.Time) time.Duration {
	const normal = 2 * time.Millisecond
	l := a.link
	if l == nil || !l.adaptiveAccounts.Load() || !first.feedback || first.queuedAt.IsZero() {
		return normal
	}
	// One shared deadline across routing, writer contention and preemption.
	if !first.feedbackUntil.IsZero() {
		return max(0, min(32*time.Millisecond, first.feedbackUntil.Sub(now)))
	}
	at, service := a.controlServiceAt.Load(), time.Duration(a.controlServiceMean.Load())
	if service < 50*time.Millisecond || at <= 0 || !rc35Fresh(time.Unix(0, at), now, 3*time.Second) {
		return normal
	}
	last := l.recentFeedbackBulk()
	if last <= 0 || !rc35Fresh(time.Unix(0, last), now, 300*time.Millisecond) {
		return normal
	}
	// A batch which waited for a prior command already paid this cost.
	// Keep the original deadline even after an urgent preemption.
	return max(0, min(12*time.Millisecond, service/6)-max(0, now.Sub(first.queuedAt)))
}
