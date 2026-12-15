package tunnel

import (
	"context"
	"slices"
	"time"

	"itom.local/mailstream"
)

const (
	mainProbeTick    = 500 * time.Millisecond
	accountGroupTick = mainProbeTick
	accountWindow    = 12 * accountGroupTick
	ingressProbeTick = 8 * time.Second
)

type accountRTTValue struct {
	at time.Time
	ms int64
}
type accountRTTHistory struct {
	values      [16]accountRTTValue
	next        int
	latestToken uint64
	latestAt    time.Time
	latestMS    int64
	failures    uint64
}
type AccountPathRTT struct {
	MinMS, MedianMS, P95MS, P99MS, LatestMS, MaxMS int64
	Samples                                        int
	Failures                                       uint64
	LatestAtMS                                     int64
}

func (h *accountRTTHistory) record(r mailstream.PathProbeResult) {
	ms := int64(0)
	if r.Err == nil && r.RTT > 0 {
		ms = max(1, r.RTT.Milliseconds())
		h.values[h.next] = accountRTTValue{r.Completed, ms}
		h.next = (h.next + 1) % len(h.values)
	} else {
		h.failures++
	}
	if r.Token >= h.latestToken {
		h.latestToken = r.Token
		h.latestAt = r.Completed
		h.latestMS = ms
	}
}
func (h *accountRTTHistory) snapshot(now time.Time) AccountPathRTT {
	r := AccountPathRTT{Failures: h.failures}
	var samples [len(h.values)]int64
	for _, v := range h.values {
		if v.ms <= 0 || now.Sub(v.at) < 0 || now.Sub(v.at) > accountWindow {
			continue
		}
		samples[r.Samples] = v.ms
		r.Samples++
	}
	// Median and nearest-rank tails use the same success window. A timeout is
	// recorded as a failure and can never supply an artificial zero RTT.
	if n := r.Samples; n > 0 {
		slices.Sort(samples[:n])
		r.MinMS, r.MaxMS = samples[0], samples[n-1]
		r.MedianMS = (samples[(n-1)/2] + samples[n/2] + 1) / 2
		r.P95MS = samples[(95*n-1)/100]
		r.P99MS = samples[(99*n-1)/100]
	}
	if !h.latestAt.IsZero() && now.Sub(h.latestAt) >= 0 && now.Sub(h.latestAt) <= accountWindow {
		r.LatestMS = h.latestMS
		r.LatestAtMS = h.latestAt.UnixMilli()
	}
	return r
}

// A sweep is at most eight pinned slots (4s), within the 6s diagnostic
// window. Each member is offered a slot even if an earlier one was busy.
// A changing grant never leaves a saved index pointing outside the new set.
func nextProbeGroup(accounts []string, last string) []string {
	if len(accounts) == 0 {
		return nil
	}
	start := 0
	for start < len(accounts) && accounts[start] <= last {
		start++
	}
	if start == len(accounts) {
		start = 0
	}
	width := (len(accounts) + 7) / 8
	return accounts[start:min(len(accounts), start+width)]
}

// Alternate the two clocks. One delayed wakeup can consume only one
// slot. Resynchronise from actual wall time after a scheduling pause,
// without a backlog of probes or back-to-back work on the next tick.
type probeClock struct {
	pinned bool
}

func (p *probeClock) take() (pinned bool, next time.Duration) {
	pinned = p.pinned
	p.pinned = !p.pinned
	step := mainProbeTick / 2
	if pinned {
		step = accountGroupTick / 2
	}
	return pinned, step
}

// A busy publisher can decline the only opportunity in a short phase.
// For a single-account turn, recheck local admission twice inside the
// same slot. Never carry work to the next tick or repeat a submitted probe.
type pinnedSweep struct {
	last, deferred string
	started        time.Time
	rechecks       int
}

func (s *pinnedSweep) offerSnapshot(now time.Time, active []string, complete bool, start func(string) bool) {
	if !complete && len(active) == 0 {
		// Lock contention cost this slot. Keep only the rotation cursor.
		*s = pinnedSweep{last: s.last}
		return
	}
	s.offer(now, active, start)
}

func (s *pinnedSweep) offer(now time.Time, active []string, start func(string) bool) {
	selected := nextProbeGroup(active, s.last)
	*s = pinnedSweep{}
	if len(selected) == 0 {
		return
	}
	s.last = selected[len(selected)-1]
	for _, account := range selected {
		if !start(account) && len(selected) == 1 && len(active) <= 8 {
			s.deferred, s.started = account, now
		}
	}
}

// Return zero to leave the timer disarmed. Keep a quiet margin before
// the next adaptive tick, including after a long scheduling pause.
func (s *pinnedSweep) nextCheck(now time.Time) time.Duration {
	if s.deferred == "" || s.rechecks >= 2 || now.Before(s.started) {
		return 0
	}
	at := 60 * time.Millisecond
	if s.rechecks == 1 {
		at = 150 * time.Millisecond
	}
	return max(0, at-now.Sub(s.started))
}

func (s *pinnedSweep) recheck(now time.Time, start func(string) bool) {
	if s.deferred == "" || s.rechecks >= 2 || now.Before(s.started) || now.Sub(s.started) >= 200*time.Millisecond {
		return
	}
	s.rechecks++
	if start(s.deferred) {
		s.deferred = ""
	}
}

func (c *Client) runMailPathProbes(ctx context.Context) {
	var clock probeClock
	timer := time.NewTimer(mainProbeTick / 2)
	defer timer.Stop()
	var sweep pinnedSweep
	check := time.NewTimer(time.Hour)
	check.Stop()
	defer check.Stop()
	armCheck := func() {
		if d := sweep.nextCheck(time.Now()); d > 0 {
			check.Reset(d)
		}
	}
	start := func(account string) bool {
		// Admission revalidates the session, committed grant and spare tag.
		if err := c.session.StartPathProbe(account, time.Now()); err != nil {
			c.notePathProbeSkip(account)
			return false
		}
		return true
	}
	var storage [20]string
	results := c.session.PathProbeResults()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.session.Done():
			return
		case r := <-results:
			c.recordPathRTT(r)
		case <-check.C:
			sweep.recheck(time.Now(), start)
			armCheck()
		case <-timer.C:
			check.Stop()
			now := time.Now()
			pinned, delay := clock.take()
			timer.Reset(delay)
			c.session.ExpirePathProbes(now)
			if !pinned {
				if err := c.session.StartPathProbe("", now); err != nil {
					c.notePathProbeSkip("")
				}
				continue
			}
			active, complete := c.session.PathProbeAccountSnapshot(storage[:0])
			slices.Sort(active)
			sweep.offerSnapshot(now, active, complete, start)
			armCheck()
		}
	}
}
func (c *Client) recordPathRTT(r mailstream.PathProbeResult) {
	c.mu.Lock()
	if capture := c.pathCapture; capture != nil {
		capture.add(r)
	}
	if r.Account == "" {
		c.echo.record(r)
		p := &c.exitProbe
		if r.Err != nil {
			p.Failures++
		} else {
			p.Samples++
		}
		if r.Token >= c.latestPathToken {
			c.latestPathToken = r.Token
			p.SampledAtMS = r.Completed.UnixMilli()
			if r.Err != nil {
				p.Failure = failureCode(r.Err)
				p.RTTMillis = 0
			} else {
				p.Failure = ""
				p.RTTMillis = max(1, r.RTT.Milliseconds())
				if r.Scope == 1 {
					p.Route = "direct"
				} else {
					p.Route = "exit"
				}
			}
		}
	} else {
		if c.accountPathRTT == nil {
			c.accountPathRTT = make(map[string]*accountRTTHistory, 20)
		}
		h := c.accountPathRTT[r.Account]
		if h == nil {
			h = &accountRTTHistory{}
			c.accountPathRTT[r.Account] = h
		}
		h.record(r)
	}
	c.mu.Unlock()
	if c.traceProbes && c.trace != nil {
		scope := "mail_adaptive_exit_echo"
		event := "client_exit_probe"
		if r.Account != "" {
			scope = "mail_same_account_exit_echo"
			event = "client_account_probe"
		}
		_ = c.trace.record(map[string]any{"Event": event, "Revision": TransportRevision, "ProbeScope": scope, "Account": r.Account, "StartedAtUS": r.Started.UnixMicro(), "SampledAtMS": r.Completed.UnixMilli(), "RTTUS": r.RTT.Microseconds(), "Failure": failureCode(r.Err), "Scope": r.Scope})
	}
}
