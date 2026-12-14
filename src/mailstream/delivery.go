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
	recovery receiptRecovery
	severeUntil time.Time
	receiptRecoveryProbes uint64
	rc35 *rc35DeliveryController // isolated experimental controller, session-mutex-owned
	resume resumeHint
	resumeAtTime time.Time
	bulkSampleAt time.Time // latest unambiguous DATA RTT observation
	warmRestarts, warmAccepted uint64
	homeProbe homeProbeState
	longFlightBound bool
	queueGuardSince, queueHealthyAt time.Time
	queueGuardRecoveries uint64
	pacer                            bulkPacer
	bulkFlight                       int
	totalDelivered                   uint64
	deliveredAt, firstSent           time.Time
	rateSampleMax                    float64
	flight                           int
	limit                            int
	base                             time.Duration
	start                            time.Time
	last                             time.Time
	acked                            int
	rate                             float64
	ratePeak                         float64
	ratePeakAt                       time.Time
	limited                          bool // flight allowance blocked a queued bulk packet since the last rate sample
	bulkRTT                          time.Duration
	saturatedBase                    time.Duration
	saturatedSamples                 [128]int
	saturatedBytes                   int
	controlRTT, controlBase          time.Duration
	controlSlowUntil                 time.Time
	controlAt                        time.Time
	queueEvidenceAt, queueGuardUntil time.Time
	newBulkEpoch bool // actual idle-to-bulk publication, not delayed receipt
	bulkEpochResets, idleControlTails, relativeGuardActivations uint64
	horizon                          time.Duration
	adaptive                         bool
}

const initialDeliveryWindow = 512 << 10

// Leave 250 ms of the two-second loaded-RTT budget for protocol/control.
// This is a ceiling on measured-rate headroom, never an initial flight grant.
const maxBulkDeliveryHorizon = 1750 * time.Millisecond

// allowance is the deterministic sample-clock view used by existing model tests.
// Real dispatch and admission use allowanceAt with the current clock.
func (w *deliveryWindow) allowance() int {
	return w.allowanceAt(maxTimeStamp(w.last, w.controlAt))
}

func maxTimeStamp(a, b time.Time) time.Time {
	if b.After(a) { return b }; return a
}

func (w *deliveryWindow) allowanceAt(now time.Time) int {
	if w.rc35 != nil { return w.rc35.allowance(now,w.bulkFlight) }
	// Never release a whole historical flight during the resume probe.
	if w.newBulkEpoch {
		if w.resumeValid(now) { return w.resume.window }
		return initialDeliveryWindow
	}
	if w.limit == 0 { return initialDeliveryWindow }
	limit := w.limit
	// A control-only stall can temporarily protect the next publication, but
	// does not erase the measured window when no bulk DATA was in flight.
	if now.Before(w.controlSlowUntil) {
		limit = min(limit, max(initialDeliveryWindow, int(w.rate*.75)))
	}
	if ceiling := w.relativeFlightCeiling(now); ceiling > 0 {
		limit = min(limit, ceiling)
	}
	// RC5 home-only research arm: use measured saturated DATA receipt
	// baseline plus a bounded queue budget. This is a ceiling, not a
	// larger grant, and never applies to an unmeasured/slow bearer.
	if ceiling := w.homeFlightCeiling(); ceiling > 0 {
		return min(limit, ceiling)
	}
	return limit
}

func (w *deliveryWindow) deliveryHorizon(now time.Time) time.Duration {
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
	if now.Before(w.queueGuardUntil) {
		horizon = min(horizon, w.relativeHorizon())
	}
	return horizon
}

// RC14 cellular field captures showed queueing at 400–500ms, below the
// inherited 750ms trigger. Require two time-separated CONTROL samples AND
// measured full DATA round inflation. This is not an absolute bearer gate.
func (w *deliveryWindow) relativeHorizon() time.Duration {
	return max(500*time.Millisecond, min(time.Second, max(w.base, w.saturatedBase)+100*time.Millisecond))
}
func (w *deliveryWindow) relativeFlightCeiling(now time.Time) int {
	if !now.Before(w.queueGuardUntil) || w.rate <= 0 {
		return 0
	}
	return max(initialDeliveryWindow, int(w.rate*w.relativeHorizon().Seconds()))
}
func (w *deliveryWindow) observeSharedQueue(sample time.Duration, now time.Time) {
	w.observeQueueRecovery(sample, now)
	if !w.adaptive || w.saturatedBase == 0 || w.controlBase == 0 || w.rate < 1_500_000 || w.bulkFlight < initialDeliveryWindow*2 {
		w.queueEvidenceAt = time.Time{}
		return
	}
	baseline := max(w.base, w.saturatedBase)
	if sample <= w.controlBase+max(80*time.Millisecond, w.controlBase/2) || w.bulkRTT <= baseline+max(120*time.Millisecond, baseline/3) {
		w.queueEvidenceAt = time.Time{}
		return
	}
	if w.queueEvidenceAt.IsZero() || now.Sub(w.queueEvidenceAt) > 2*time.Second || now.Before(w.queueEvidenceAt) {
		w.queueEvidenceAt = now
		return
	}
	if now.Sub(w.queueEvidenceAt) < 100*time.Millisecond {
		return
	}
	if !now.Before(w.queueGuardUntil) {
		w.relativeGuardActivations++
		w.queueGuardSince = now
	}
	w.queueHealthyAt = time.Time{}
	w.queueGuardUntil = now.Add(3 * time.Second)
	w.pacer.guarded = true
	w.limit = min(w.allowanceAt(now), w.relativeFlightCeiling(now))
	w.queueEvidenceAt = now
}

func (w *deliveryWindow) observeInteractive(sample time.Duration, now time.Time) {
	if sample > 0 {
		w.controlAt = now
		w.controlRTT = sample
		if w.controlBase == 0 || sample < w.controlBase {
			w.controlBase = sample
		}
		w.observeSharedQueue(sample, now)
		w.checkLongFlight(now)
		// Small DATA and pings use the independent control carrier. Their
		// queued receipts expose a shared access-link backlog, unlike a
		// slow full-body FETCH. Drain bulk before browsing stalls.
		if sample > max(750*time.Millisecond, 2*w.controlBase+250*time.Millisecond) {
			// A control-provider tail alone does not prove that bulk filled
			// the shared access queue. Keep immediate flight protection below,
			// but sustain pacing only with bulk-delay evidence or severe delay.
			w.holdControl(sample, now)
			if w.bulkFlight > 0 {
				if sample >= 2*time.Second || w.bulkRTT > max(w.base, w.saturatedBase)+250*time.Millisecond {
					w.pacer.guarded = true
				}
				w.limit = min(w.allowanceAt(now), max(initialDeliveryWindow, int(w.rate*.75)))
			} else {
				w.idleControlTails++
			}
		} else {
			w.recoverControl(sample, now)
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
	marked := len(marks) > 0 && !marks[0].sent.IsZero()
	// Receipt silence alone is not application idle: the carrier may still
	// own a full flight. Do not repeatedly reset its measured capacity to
	// 512 KiB during slow callback rounds. Keep the legacy unmarked path for
	// tests and non-adaptive callers; production marks every first send.
	if w.last.IsZero() || w.newBulkEpoch || (!marked && now.Sub(w.last) > max(time.Second, 4*w.base)) {
		warm := w.newBulkEpoch && w.resumeValid(now) && sample > 0 && sample <= w.resume.baseline+100*time.Millisecond
		hint := w.resume
		w.resume = resumeHint{}
		w.newBulkEpoch = false
		w.bulkEpochResets++
		w.recovery = receiptRecovery{}
		w.start, w.acked, w.rate = now, 0, 0
		w.longFlightBound = false
		w.limit = initialDeliveryWindow
		w.bulkRTT, w.horizon = 0, 0
		w.rateSampleMax = 0
		w.ratePeak, w.ratePeakAt = 0, time.Time{}
		if warm {
			w.limit = hint.window
			w.saturatedBase = hint.baseline
			// A timely new receipt validates the small window, not the old
			// delivery rate. Do not label historical capacity as new evidence.
			w.warmAccepted++
		}
	}
	if marked {
		m := marks[0]
		if w.limited && w.bulkFlight >= initialDeliveryWindow/2 && sample > 0 {
			// Weight a full flight by bytes: one fast setup/tail fragment or
			// an unusually fast account cannot label the whole DATA path.
			bucket := min(len(w.saturatedSamples)-1, int(sample/(25*time.Millisecond)))
			w.saturatedSamples[bucket] += n
			w.saturatedBytes += n
			if w.saturatedBytes >= initialDeliveryWindow {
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
		w.bulkSampleAt = now
		if !w.recovery.progress.IsZero() && !w.recoveredData(sample) {
			w.recovery.progress, w.recovery.healthy, w.recovery.probeCap = time.Time{}, time.Time{}, 0
		}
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
		w.limit = initialDeliveryWindow
	}
	// Grow on delivered bytes while real queued work was flight-limited.
	// Waiting for a 250 ms estimator interval wastes several fast receipt
	// rounds at the start of a short transfer. Quiet/light traffic cannot grow it.
	lowQueue := w.lowQueueAt(now)
	if w.limited {
		if lowQueue {
			w.limit = min(maxPendingBytes, w.limit+n)
		} else if ceiling := int(w.rate * w.deliveryHorizon(now).Seconds()); ceiling > w.allowanceAt(now) {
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
		w.noteRecoveryInterval(rate, sample, now, marked && !marks[0].sent.Before(w.recovery.held))
		// A single sparse receipt batch is not a capacity drop. Keep a short
		// peak of compression-safe delivery samples; expire it promptly when
		// a genuinely slower path supplies lower samples for a full second.
		if rate >= w.ratePeak || now.Sub(w.ratePeakAt) >= time.Second {
			w.ratePeak, w.ratePeakAt = rate, now
		}
		w.rate = w.ratePeak
		w.checkLongFlight(now)
		w.observeHomeRate(sample, now)
		w.rateSampleMax = 0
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
			target = min(target, w.allowanceAt(now)+w.acked)
		}
		if lowQueue {
			// A partially filled publication or sparse receipt sample is not
			// congestion. Preserve the byte-clocked allowance until queue delay
			// provides evidence that it should contract.
			target = max(target, w.allowanceAt(now))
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
		if p.kind == frameData && p.attempts > 0 {
			s.delivery.flight -= len(p.wire)
			if !p.priority {
				s.delivery.bulkFlight = max(0, s.delivery.bulkFlight-len(p.wire))
			}
		}
		s.removePendingLocked(seq, p, false)
		sequences = append(sequences, seq)
	}
	s.notifyLocked()
	s.mu.Unlock()
	if storage, ok := s.link.(interface{ Abandon(SessionID, uint64) }); ok {
		for _, seq := range sequences {
			storage.Abandon(s.cipher.id, seq)
		}
	}
}

// Capture delivery state at first publication. The initial flight of a fresh
// burst starts a new sending interval, excluding application-idle time.
func (w *deliveryWindow) sent(n int, now time.Time, bulk bool) deliveryMark {
	if w.rc35 != nil { return w.rc35Sent(n,now,bulk) }
	w.flight += n
	if !bulk || !w.adaptive {
		return deliveryMark{}
	}
	if w.bulkFlight == 0 {
		w.firstSent = now
		if w.needsBulkEpoch(now) {
			w.recovery = receiptRecovery{}
			w.beginResume(now, w.resumeAt(now))
			w.newBulkEpoch = true
			// A drained flight is not proof that an active guard has expired.
			w.pacer.guarded = now.Before(w.queueGuardUntil) || now.Before(w.controlSlowUntil)
			w.queueEvidenceAt, w.queueHealthyAt = time.Time{}, time.Time{}
			if !now.Before(w.queueGuardUntil) {
				w.queueGuardUntil, w.queueGuardSince = time.Time{}, time.Time{}
			}
			w.homeProbe.reset()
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
