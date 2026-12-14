package mailstream

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const (
	readerHintVersion = 1
	readerLookback    = 2 * time.Second
	readerHintTTL     = 1500 * time.Millisecond
)

// Single CONTROL reader, concurrent hint sampling. Repeated delays and
// a severe stall have different lifetimes. Neither survives replacement.
type readerHistory struct {
	previous, latest int64
	third, severe    atomic.Int64
}

func (h *readerHistory) observe(start, end time.Time) {
	if end.Sub(start) < 60*time.Millisecond {
		return
	}
	if end.Sub(start) >= 200*time.Millisecond {
		h.severe.Store(end.UnixNano())
	}
	h.third.Store(h.previous)
	h.previous, h.latest = h.latest, end.UnixNano()
}

func recentReaderSample(ns int64, now time.Time) bool {
	age := now.UnixNano() - ns
	return ns > 0 && age >= 0 && age <= int64(readerLookback)
}

// Report only exceptional or repeated stalls relative to a healthy group. Use stable
// names, since the two inventories can list the same accounts differently.
// No waiting behind the reader or the grant controller on the probe path.
func (l *IMAPLink) readerHint(id SessionID, now time.Time) []byte {
	if !l.adaptiveAccounts.Load() || !l.mu.TryLock() {
		return nil
	}
	var eligible [20]bool
	for i, a := range l.accounts {
		eligible[i] = l.pathProbeEligibleLocked(id, a.config.ID)
	}
	l.mu.Unlock()
	var slow, severe [20]string
	n, extra, total := 0, 0, 0
	for i, a := range l.accounts {
		if !eligible[i] || !a.mu.TryLock() {
			continue
		}
		p := a.control
		ready := a.id == id && a.ready && !a.failed && !a.scaleBlocked.Load() && !a.parking.Load()
		a.mu.Unlock()
		if !ready || p == nil || !recentReaderSample(p.latencyAt.Load(), now) {
			continue
		}
		total++
		if recentReaderSample(p.readerHistory.third.Load(), now) {
			slow[n] = a.config.ID
			n++
		} else if ns := p.readerHistory.severe.Load(); ns > 0 && rc35Fresh(time.Unix(0, ns), now, 750*time.Millisecond) {
			severe[extra] = a.config.ID
			extra++
		}
	}
	if total < 5 || 2*n > total {
		n = 0
	} else if 2*(n+extra) <= total {
		// One adaptive period plus scheduling slack. Preserve the stronger
		// evidence if multiple readers pause together.
		n += copy(slow[n:], severe[:extra])
	}
	slices.Sort(slow[:n])
	return append([]byte{readerHintVersion}, strings.Join(slow[:n], ",")...)
}

// Protected by IMAPLink.mu. No change to eligibility, account health,
// flow control or grant membership. A newer empty list clears the bias.
type readerAdvice struct {
	id      SessionID
	token   uint64
	reports uint64
	at      time.Time
	slow    [20]bool
}

func (l *IMAPLink) acceptReaderHint(id SessionID, token uint64, b []byte, now time.Time) {
	if len(b) == 0 || len(b) > 410 || b[0] != readerHintVersion || !l.adaptiveAccounts.Load() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if id == (SessionID{}) || token == 0 || l.attached != id || l.grantSession != id || l.peerSession != id ||
		l.grantChanging || l.readerAdvice.id == id && token <= l.readerAdvice.token {
		return
	}
	next := readerAdvice{id: id, token: token, at: now, reports: 1}
	if l.readerAdvice.id == id {
		next.reports += l.readerAdvice.reports
	}
	if len(b) > 1 {
		last, n := "", 0
		for name := range strings.SplitSeq(string(b[1:]), ",") {
			n++
			if name <= last || !validIdentity(name) || !l.stableGrant[name] || !l.peers[name] || len(l.stableGrant) < 5 || 2*n > len(l.stableGrant) {
				return
			}
			index := slices.IndexFunc(l.accounts, func(a *mailAccountState) bool { return a.config.ID == name })
			if index < 0 {
				return
			}
			next.slow[index] = true
			last = name
		}
	}
	l.readerAdvice = next
}

// Read under the same link lock as the eligible account set.
func (l *IMAPLink) recentReaderAdviceLocked(id SessionID, now time.Time) [20]bool {
	r := &l.readerAdvice
	if age := now.Sub(r.at); r.id == id && !l.grantChanging && age >= 0 && age <= readerHintTTL {
		return r.slow
	}
	return [20]bool{}
}

// Only combine independent sources of delay when at least two eligible
// paths still have no warning. Otherwise prefer the directional evidence.
func combineReaderDelays(directional, rounds, allowed [20]bool) [20]bool {
	var combined [20]bool
	healthy := 0
	for i, ok := range allowed {
		combined[i] = directional[i] || rounds[i]
		if ok && !combined[i] {
			healthy++
		}
	}
	if healthy < 2 {
		return directional
	}
	return combined
}

// One encrypted, best-effort capability announcement after a real adaptive
// reply. Older readers ignore unknown scopes. Without it the client always
// uses the original empty request. No extra challenges or acknowledgments.
func (s *Session) announceReaderHints(ctx context.Context, l *IMAPLink, token uint64) {
	if !l.adaptiveAccounts.Load() || s.readerHints.Load() {
		return
	}
	plain, err := (frame{kind: frameAccountPong, stream: pathReaderSupport, offset: token, data: []byte{readerHintVersion}}).encode()
	if err != nil {
		return
	}
	wire, _, err := s.cipher.seal(plain)
	if err == nil && l.Send(ctx, wire, true) == nil {
		s.readerHints.Store(true)
	}
}
