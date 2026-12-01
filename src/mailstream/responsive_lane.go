package mailstream

import (
	"context"
	"errors"
	"time"
)

// Setup is a property of a newly admitted stream, not its destination or
// encrypted application content. A long-lived small stream gets the same
// treatment as a heartbeat, without looking at the probe payload.
func (s *Session) interactiveLaneLocked(f frame, priority bool) (responsive, setup bool) {
	if !priority {
		return false, false
	}
	switch f.kind {
	case framePing, framePong:
		return true, false
	case frameOpen, frameOpenOK:
		return false, true
	case frameData:
		if stream := s.streams[f.stream]; stream != nil && !stream.createdAt.IsZero() {
			// Keep young streams on the ordinary CONTROL lane throughout short
			// request/response and teardown bursts. They remain high priority, but
			// cannot consume the reserved established-flow capacity.
			if time.Since(stream.createdAt) < 5*time.Second {
				return false, true
			}
			return true, false
		}
	}
	return false, false
}

// Reserve three out of at least six eligible accounts; no extra sockets, no
// changes to DATA allocation. Use the current authenticated grant mask so
// parked accounts cannot consume this capacity.
func controlLaneAccounts(allowed [20]bool, responsive bool) [20]bool {
	count := 0
	for _, v := range allowed {
		if v {
			count++
		}
	}
	if count < 6 {
		return allowed
	}
	reserved := 0
	for i, v := range allowed {
		if !v {
			continue
		}
		if reserved < 3 {
			reserved++
			allowed[i] = responsive
		} else {
			allowed[i] = !responsive
		}
	}
	return allowed
}

// A locked account is conservatively treated as potentially healthy. Only
// a partition with no usable writer falls back to the complete grant. A busy
// but healthy writer does not justify borrowing the other lane's capacity.
func (l *IMAPLink) availableControlLane(allowed [20]bool, responsive bool, id SessionID) [20]bool {
	lane := controlLaneAccounts(allowed, responsive)
	for i, a := range l.accounts {
		if !lane[i] {
			continue
		}
		if !a.mu.TryLock() {
			return lane
		}
		viable := a.ready && !a.failed && !a.writerRecovering && !a.parking.Load() && !a.scaleBlocked.Load() && a.id == id && a.controlWriter != nil && a.interactive != nil
		a.mu.Unlock()
		if viable {
			return lane
		}
	}
	return allowed
}

func (l *IMAPLink) SendSetup(ctx context.Context, body []byte) error {
	if l.mobileFeedback.Load() {
		return l.SendInteractive(ctx, body)
	}
	now := time.Now().UnixNano()
	last := l.lastSetup.Swap(now)
	if last == 0 || now-last >= int64(time.Second) {
		return l.SendInteractive(ctx, body)
	}
	return l.Send(ctx, body, true)
}
func (l *IMAPLink) SendResponsive(ctx context.Context, body []byte) error {
	if l.mobileFeedback.Load() {
		return l.SendInteractive(ctx, body)
	}
	// Use the entire authenticated grant only when the chosen writer is
	// actually idle. Preserve the reserved lane for queueing under pressure.
	first, e := l.sendClassLane(ctx, body, true, nil, false, false, false, true, true)
	if errors.Is(e, ErrCapacity) {
		first, e = l.sendClassLane(ctx, body, true, nil, false, false, false, true, false)
	}
	if e != nil {
		return e
	}
	// A stream's age does not make every application fragment an isolated
	// request. Bound redundant publications across all established flows.
	now := time.Now().UnixNano()
	last := l.lastResponsive.Swap(now)
	if last != 0 && now-last < int64(100*time.Millisecond) {
		return nil
	}
	second, err := l.sendClassLane(ctx, body, true, first, false, false, false, true, true)
	if err == nil {
		_, _ = l.sendClassLane(ctx, body, true, first, false, false, false, true, true, second)
	}
	return nil
}
