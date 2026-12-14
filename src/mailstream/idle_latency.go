package mailstream

import (
	"context"
	"time"
)

// Keep every server control socket authenticated, but don't flood the
// provider with active-rate FETCH loops for the seven unallocated mailboxes.
// These can still carry a new HELLO or become part of a grant immediately.
func (a *mailAccountState) controlReadDelay() time.Duration {
	l := a.link
	if l.client {
		return time.Millisecond
	}
	l.mu.Lock()
	standby := l.grantSession != (SessionID{}) && !l.grant[a.config.ID]
	l.mu.Unlock()
	if standby {
		return 40 * time.Millisecond
	}
	return time.Millisecond
}

// Only the independent interactive APPEND completion updates this score.
// Use a short EWMA plus dispersion rather than selecting lucky minima.
func (a *mailAccountState) observeControlPublication(d time.Duration) {
	sample := int64(d)
	if sample <= 0 {
		return
	}
	for old := a.controlServiceMean.Load(); ; old = a.controlServiceMean.Load() {
		next := sample
		if old > 0 {
			next = (7*old + sample) / 8
		}
		if a.controlServiceMean.CompareAndSwap(old, next) {
			if old > 0 {
				delta := sample - old
				if delta < 0 {
					delta = -delta
				}
				for prev := a.controlServiceJitter.Load(); ; prev = a.controlServiceJitter.Load() {
					if a.controlServiceJitter.CompareAndSwap(prev, (7*prev+delta)/8) {
						break
					}
				}
			}
			break
		}
	}
	a.controlServiceAt.Store(time.Now().UnixNano())
}

// One bounded reconnect at the last fully consumed control UID. A changed
// UIDVALIDITY or failed attempt is never accepted; grant repair can use a spare.
func (a *mailAccountState) recoverControlReader(old *mailPipe) (*mailPipe, error) {
	if old == nil || old.validity == 0 || old.invalid.Load() {
		return nil, ErrProtocol
	}
	a.phase("control_reconnecting")
	ctx, cancel := context.WithTimeout(a.ctx, 4*time.Second)
	defer cancel()
	select {
	case a.link.login <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-a.link.login }()
	fresh, err := a.reopenReader(ctx, &readerCheckpoint{pipe: old, folder: a.link.controlFolder(false)}, false, SessionID{})
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.control = fresh
	a.ready = true
	a.stage = "serving"
	a.failure = ""
	a.mu.Unlock()
	a.controlReconnects.Add(1)
	a.link.notify()
	return fresh, nil
}
