package mailstream

import "time"

// Application credit limits memory, not network queues. Limit publication
// separately using authenticated delivery receipts. A fast mailbox server must
// not dump the entire 32 MiB memory allowance onto a slow mobile reader.
// All fields are owned by Session.mu.
type deliveryMark struct {
	delivered                    uint64
	deliveredAt, firstSent, sent time.Time
}

type deliveryWindow struct {
	boundedHomePacing       bool
	homeFlightCap           int
	homeDrainUntil          time.Time
	homeLastFastReceipt     time.Time
	homeDrainProbeUntil     time.Time
	homeQueueLimits         uint64
	pacer                   bulkPacer
	mobile                  mobileFlow
	bulkFlight              int
	totalDelivered          uint64
	deliveredAt, firstSent  time.Time
	rateSampleMax           float64
	flight                  int
	limit                   int
	base                    time.Duration
	start                   time.Time
	last                    time.Time
	acked                   int
	rate                    float64
	ratePeak                float64
	ratePeakAt              time.Time
	limited                 bool // flight allowance blocked a queued bulk packet since the last rate sample
	bulkRTT                 time.Duration
	saturatedBase           time.Duration
	saturatedSamples        [128]int
	saturatedBytes          int
	controlRTT, controlBase time.Duration
	controlSlowUntil        time.Time
	horizon                 time.Duration
	adaptive                bool
	latencyFirst            bool
	startupFlight           int // experimental compact-only desktop startup cap
}

const initialDeliveryWindow = 512 << 10
const desktopDeliveryWindow = 8 << 20
const desktopPacingRate = 27_000_000

// Experimental latency-first desktop envelope: leave capacity for CONTROL
// rather than filling all available pending storage. Measured rate adaptation
// still operates below this ceiling; cellular keeps its independent policy.
const latencyFirstMaxFlight = 10 << 20
const latencyFirstMaxRate = 34e6 // authenticated wire bytes per second

// Leave 250 ms of the two-second loaded-RTT budget for protocol/control.
// This is a ceiling on measured-rate headroom, never an initial flight grant.
const maxBulkDeliveryHorizon = 1750 * time.Millisecond

// A compact endpoint may experiment with a bounded initial desktop flight.
// Cellular always retains the original policy; no measured-rate limit changes.
func (w *deliveryWindow) startupWindow() int {
	if w.mobile.enabled {
		return initialDeliveryWindow
	}
	return min(2<<20, max(initialDeliveryWindow, w.startupFlight))
}

func (w *deliveryWindow) allowance() int { return w.allowanceAt(time.Now()) }
func (w *deliveryWindow) allowanceAt(now time.Time) int {
	if w.mobile.enabled {
		return w.mobile.window(w.base, w.saturatedBase, now)
	}
	if w.boundedHomePacing {
		return w.homeAllowance(now)
	}
	if w.limit == 0 {
		return w.startupWindow()
	}
	limit := w.limit
	if w.latencyFirst && w.adaptive {
		limit = min(limit, latencyFirstMaxFlight)
	}
	// Once combined bulk/interactive delay or severe interactive delay has
	// armed the guard, keep a measured envelope for the rest of the burst.
	// Expiry of the short alarm is not proof of recovered capacity; immediate
	// ACK-clocked regrowth can refill the same weak shared access queue.
	if w.adaptive && w.pacer.guarded && w.rate > 0 {
		budget := min(maxBulkDeliveryHorizon, max(750*time.Millisecond, max(w.base, w.saturatedBase)+150*time.Millisecond))
		limit = min(limit, max(initialDeliveryWindow, int(w.rate*budget.Seconds())))
	}
	return limit
}

func (w *deliveryWindow) homeAllowance(now time.Time) int {
	if w.homeFlightCap == 0 {
		return desktopDeliveryWindow
	}
	// Restore up to 2 MiB of flight per second after the last congestion
	// observation. Returning directly to 8 MiB can refill the same queue.
	recovery := min(4*time.Second, max(0, now.Sub(w.homeDrainUntil)))
	return min(desktopDeliveryWindow, w.homeFlightCap+int(recovery.Seconds()*(2<<20)))
}

func (w *deliveryWindow) observeHomeQueue(sample time.Duration, now time.Time) {
	// Require fresh, independent evidence from local outbound DATA and
	// interactive receipts. A slow reply or the remote sender's backlog
	// should not shrink the healthy local sender's flight.
	baseline := w.saturatedBase
	if baseline == 0 {
		baseline = max(200*time.Millisecond, w.base)
	}
	if w.bulkFlight < 2<<20 || w.rate <= 0 || now.Sub(w.last) > 500*time.Millisecond ||
		sample < max(350*time.Millisecond, w.controlBase+125*time.Millisecond) ||
		w.bulkRTT < max(450*time.Millisecond, min(350*time.Millisecond, baseline)+175*time.Millisecond) {
		return
	}
	current := w.homeAllowance(now)
	budget := min(350*time.Millisecond, baseline+50*time.Millisecond)
	target := max(2<<20, int(min(desktopPacingRate, w.rate)*budget.Seconds()))
	if current == desktopDeliveryWindow && target < current && now.Sub(w.homeLastFastReceipt) <= 5*time.Second {
		w.homeDrainProbeUntil = now.Add(6 * time.Second)
	}
	if target < current {
		w.homeQueueLimits++
	}
	w.homeFlightCap = min(current, target)
	w.homeDrainUntil = now.Add(750 * time.Millisecond)
}

func (w *deliveryWindow) deliveryHorizon(now time.Time) time.Duration {
	if w.mobile.enabled {
		return w.mobile.horizon(w.base, w.saturatedBase)
	}
	horizon := min(maxBulkDeliveryHorizon, max(500*time.Millisecond, w.base+250*time.Millisecond))
	if w.saturatedBase > 0 {
		// Learn the full DATA path from a complete flight-limited round,
		// rather than its fastest small fragment. Queue growth must not
		// raise the minimum observed round baseline.
		horizon = max(horizon, min(maxBulkDeliveryHorizon, 2*w.saturatedBase+500*time.Millisecond))
	}
	if now.Before(w.controlSlowUntil) {
		horizon = min(horizon, 750*time.Millisecond)
	}
	return horizon
}

func (w *deliveryWindow) observeInteractive(sample time.Duration, now time.Time) {
	if sample > 0 {
		w.controlRTT = sample
		if w.mobile.enabled {
			w.mobile.observeDelay(sample, w.controlBase, now, w.bulkFlight > 0)
		}
		if w.controlBase == 0 || sample < w.controlBase {
			w.controlBase = sample
		}
		if w.boundedHomePacing && !w.mobile.enabled {
			w.observeHomeQueue(sample, now)
			return
		}
		// Small DATA and pings use the independent control carrier. Their
		// queued receipts expose a shared access-link backlog, unlike a
		// slow full-body FETCH. Drain bulk before browsing stalls.
		// RC2 field replay: a 214ms CONTROL receipt and a 554ms bulk
		// receipt on a 275ms saturated baseline were ignored by the old
		// 750ms alarm. On an already measured desktop flight, require both
		// independent delay signals before reducing the queue allowance.
		// Keep the learned saturated BDP, not the tiny initial window.
		bulkBase := max(w.base, w.saturatedBase)
		if !w.mobile.enabled && w.adaptive && w.rate > 0 && bulkBase > 0 &&
			w.bulkFlight >= initialDeliveryWindow &&
			sample >= max(200*time.Millisecond, w.controlBase+75*time.Millisecond) &&
			w.bulkRTT >= bulkBase+150*time.Millisecond {
			w.pacer.guarded = true
			w.controlSlowUntil = now.Add(2 * time.Second)
			budget := min(750*time.Millisecond, max(350*time.Millisecond, bulkBase+150*time.Millisecond))
			w.limit = min(w.allowance(), max(initialDeliveryWindow, int(w.rate*budget.Seconds())))
			return
		}
		if sample > max(750*time.Millisecond, 2*w.controlBase+250*time.Millisecond) {
			// A control-provider tail alone does not prove that bulk filled
			// the shared access queue. Keep immediate flight protection below,
			// but sustain pacing only with bulk-delay evidence or severe delay.
			if sample >= 2*time.Second || w.bulkRTT > max(w.base, w.saturatedBase)+250*time.Millisecond {
				w.pacer.guarded = true
			}
			w.controlSlowUntil = now.Add(2 * time.Second)
			w.limit = min(w.allowance(), max(initialDeliveryWindow, int(w.rate*.75)))
		}
	}
}

func (w *deliveryWindow) delivered(n int, sample time.Duration, now time.Time, bulk bool, marks ...deliveryMark) {
	w.flight -= n
	// Interactive DATA bypasses the bulk allowance; its smaller, faster receipts
	// cannot train the capacity estimate or minimum RTT of the bulk carrier.
	if !bulk {
		w.observeInteractive(sample, now)
		return
	}
	// Light probes and an idle opposite direction are not capacity samples.
	// Restart from a safe flight bound, without dividing bytes by an idle gap.
	activeMobileFlight := w.mobile.enabled && (w.bulkFlight > n || w.limited || w.pacer.deferrals > w.mobile.lastDeferrals)
	if w.last.IsZero() || !activeMobileFlight && now.Sub(w.last) > max(time.Second, 4*w.base) {
		w.start, w.acked, w.rate = now, 0, 0
		w.limit = w.startupWindow()
		w.bulkRTT, w.horizon = 0, 0
		w.rateSampleMax = 0
		w.ratePeak, w.ratePeakAt = 0, time.Time{}
	}
	if len(marks) > 0 && !marks[0].sent.IsZero() {
		m := marks[0]
		if w.limited && w.bulkFlight >= func() int {
			if w.mobile.enabled {
				return maxPayload
			}
			return initialDeliveryWindow / 2
		}() && sample > 0 {
			// Weight a full flight by bytes: one fast setup/tail fragment or
			// an unusually fast account cannot label the whole DATA path.
			bucket := min(len(w.saturatedSamples)-1, int(sample/(25*time.Millisecond)))
			w.saturatedSamples[bucket] += n
			w.saturatedBytes += n
			if w.saturatedBytes >= initialDeliveryWindow || w.mobile.enabled && w.saturatedBytes >= 2*maxWire {
				left := (w.saturatedBytes + 1) / 2
				for i, bytes := range w.saturatedSamples {
					left -= bytes
					if left <= 0 {
						baseline := time.Duration(i+1) * 25 * time.Millisecond
						if w.saturatedBase == 0 || baseline < w.saturatedBase {
							w.saturatedBase = baseline
						}
						break
					}
				}
				clear(w.saturatedSamples[:])
				w.saturatedBytes = 0
			}
		}
		w.bulkFlight = max(0, w.bulkFlight-n)
		w.totalDelivered += uint64(n)
		// Use both the sending interval and the delivery interval recorded
		// with this packet. A compressed ACK train cannot turn a slow link
		// into an apparently fast one merely by arriving within 250 ms.
		interval := max(m.sent.Sub(m.firstSent), now.Sub(m.deliveredAt))
		if interval > 0 && w.totalDelivered >= m.delivered {
			w.rateSampleMax = max(w.rateSampleMax, float64(w.totalDelivered-m.delivered)/interval.Seconds())
		}
		w.deliveredAt = now
		if m.sent.After(w.firstSent) {
			w.firstSent = m.sent
		}
	}
	w.last = now
	if sample > 0 {
		if w.bulkRTT == 0 {
			w.bulkRTT = sample
		} else {
			w.bulkRTT = (7*w.bulkRTT + sample) / 8
		}
	}
	if sample > 0 && (w.base == 0 || sample < w.base) {
		w.base = sample
	}
	if w.start.IsZero() {
		w.start = now
	}
	w.acked += n
	if w.limit == 0 {
		w.limit = w.startupWindow()
	}
	// Grow on delivered bytes while real queued work was flight-limited.
	// Waiting for a 250 ms estimator interval wastes several fast receipt
	// rounds at the start of a short transfer. Quiet/light traffic cannot grow it.
	lowQueue := w.bulkRTT <= w.base+250*time.Millisecond && !now.Before(w.controlSlowUntil)
	if w.limited {
		if lowQueue {
			w.limit = min(maxPendingBytes, w.limit+n)
		} else if ceiling := int(w.rate * w.deliveryHorizon(now).Seconds()); ceiling > w.allowance() {
			// Spend already measured headroom on the ACK clock rather than
			// pausing another estimator interval on every slow receipt round.
			w.limit = min(maxPendingBytes, min(ceiling, w.limit+n))
		}
	}
	// Grow from measured delivered rate, not a delay threshold or an entire
	// extra flight per clustered ACK batch. The initial flight is enough to
	// measure a fast path, while doubling it before a sample floods a 7 Mbps link.
	if elapsed := now.Sub(w.start); elapsed >= 250*time.Millisecond {
		rate := float64(w.acked) / elapsed.Seconds()
		if w.rateSampleMax > 0 {
			rate = min(rate, w.rateSampleMax)
		}
		w.rateSampleMax = 0
		if w.mobile.enabled {
			limited := w.limited || w.pacer.deferrals > w.mobile.lastDeferrals
			w.mobile.lastDeferrals = w.pacer.deferrals
			w.mobile.observeRate(rate, now, limited, w.bulkRTT, max(w.base, w.saturatedBase))
		}
		// A single sparse receipt batch is not a capacity drop. Keep a short
		// peak of compression-safe delivery samples; expire it promptly when
		// a genuinely slower path supplies lower samples for a full second.
		if rate >= w.ratePeak || now.Sub(w.ratePeakAt) >= time.Second {
			w.ratePeak, w.ratePeakAt = rate, now
		}
		w.rate = w.ratePeak
		if w.boundedHomePacing && !w.mobile.enabled && rate >= 18_000_000 {
			w.homeLastFastReceipt = now
		}
		// Use the minimum bulk path RTT plus a finite queue allowance. A
		// small setup response can have a much faster FETCH/receipt path than
		// full DATA. When we blocked queued bytes, probe beyond that baseline
		// using measured delivery rate. Otherwise rate * baseline reinforces
		// a 512 KiB / bulk-RTT ceiling forever, even on a capable mobile link.
		horizon := w.deliveryHorizon(now)
		w.horizon = horizon
		target := int(w.rate * horizon.Seconds())
		if !lowQueue {
			// Slow/compressed callbacks may permit a rate-based probe, never
			// an unmeasured extra flight. Grow by at most bytes just delivered;
			// the independent send/delivery clock still bounds the rate sample.
			target = min(target, w.allowance()+w.acked)
		}
		if lowQueue {
			// A partially filled publication or sparse receipt sample is not
			// congestion. Preserve the byte-clocked allowance until queue delay
			// provides evidence that it should contract.
			target = max(target, w.allowance())
		}
		w.limited = false
		w.limit = min(maxPendingBytes, max(initialDeliveryWindow, target))
		w.start, w.acked = now, 0
	}
}

func retryAfter(p *pendingPacket, rto time.Duration) time.Duration {
	// Rare negotiation messages must not accumulate exponential backoff
	// across obsolete paths during a live grant repair.
	if negotiationControl(p.kind) {
		return min(rto, time.Second)
	}
	// IMAP/TCP queueing is not datagram loss. Repeating an entire large
	// MIME body every RTO amplified the backlog that delayed its receipt.
	if !p.priority {
		rto = max(rto, 3*time.Second)
	}
	return min(time.Minute, rto*time.Duration(1<<min(max(p.attempts-1, 0), 5)))
}

// A speedtest may close a transfer while its sender still has read-ahead
// queued. RESET makes those bytes obsolete; keeping them in the reliable retry
// set starved unrelated browsing long after the speedtest had ended.
func (s *Session) abandonStream(stream uint32) {
	var sequences []uint64
	s.mu.Lock()
	for seq, p := range s.pending {
		if p.stream != stream || (p.kind != frameData && p.kind != frameFIN && p.kind != frameOpen && p.kind != frameOpenOK) {
			continue
		}
		s.pendingBytes -= len(p.wire)
		if p.kind == frameData && p.attempts > 0 {
			s.delivery.flight -= len(p.wire)
			if !p.priority {
				s.delivery.bulkFlight = max(0, s.delivery.bulkFlight-len(p.wire))
			}
		}
		delete(s.pending, seq)
		sequences = append(sequences, seq)
	}
	s.notifyLocked()
	s.mu.Unlock()
	if s.cipher != nil && s.cipher.compact != nil {
		for _, seq := range sequences {
			if err := s.cipher.compact.Abandon(seq); err != nil {
				s.fail(err)
				return
			}
		}
	}
	if storage, ok := s.link.(interface{ Abandon(SessionID, uint64) }); ok {
		for _, seq := range sequences {
			storage.Abandon(s.cipher.id, seq)
		}
	}
}

// Capture delivery state at first publication. The initial flight of a fresh
// burst starts a new sending interval, excluding application-idle time.
func (w *deliveryWindow) sent(n int, now time.Time, bulk bool) deliveryMark {
	w.flight += n
	if !bulk || !w.adaptive {
		return deliveryMark{}
	}
	if w.bulkFlight == 0 {
		w.firstSent = now
		if w.last.IsZero() || now.Sub(w.last) > max(time.Second, 4*w.base) {
			w.pacer.guarded = false
			w.saturatedBase = 0
			clear(w.saturatedSamples[:])
			w.saturatedBytes = 0
		}
	}
	w.bulkFlight += n
	at := w.deliveredAt
	if at.Before(w.firstSent) {
		at = w.firstSent
	}
	return deliveryMark{w.totalDelivered, at, w.firstSent, now}
}
