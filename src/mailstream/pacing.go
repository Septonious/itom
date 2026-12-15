package mailstream

import "time"

// Pace measured bulk delivery in MIME-sized bursts. Pacing individual packets
// would leave the APPEND actors publishing many small, expensive containers.
// Initial/unmeasured flights and the independent control carrier are unchanged.
// All state belongs to Session.mu; no additional queue or storage is allocated.
type bulkPacer struct {
	started   time.Time
	bytes     int
	deferrals uint64
	guarded   bool
}

func (w *deliveryWindow) pacingRate(now time.Time) float64 {
	if w.rc35 != nil {
		if w.needsBulkEpoch(now) {return 0}
		return w.rc35.pacing(now,w.bulkFlight)
	}
	if w.needsBulkEpoch(now) {
		return w.resumeAt(now).rate
	}
	if w.newBulkEpoch {
		if w.resumeValid(now) {
			return w.resume.rate
		}
		return 0
	}
	// Keep the qualified startup and slow-provider behavior. Smooth publication
	// only after independent control receipts expose shared-link queueing. Keep
	// that burst smooth until idle; cycling it off mid-transfer refills the queue.
	if !w.adaptive || w.rate <= 0 || w.saturatedBase == 0 {
		return 0
	}
	// A recent control tail can precede the next publication. If an
	// independently measured DATA round is also inflated, bound that first
	// burst without turning an idle provider-only tail into a persistent guard.
	if now.Before(w.controlSlowUntil) && (w.controlRTT >= 2*time.Second || w.bulkRTT > max(w.base, w.saturatedBase)+250*time.Millisecond) {
		return w.homePacingCeiling(w.rate)
	}
	// Do not release a complete slow flight on one compressed ACK train.
	// Keep discovery headroom while the rate is still climbing, without
	// overriding an active shared-queue guard.
	if !w.pacer.guarded && w.rate < 1_500_000 && w.saturatedBase >= 400*time.Millisecond {
		return max(435_000, w.rate*1.28)
	}
	if !w.pacer.guarded {
		// Once multiple MIME containers fit in a measured flight, a burst
		// of compressed receipts must not release the whole flight at once.
		// Retain headroom to discover bandwidth on a faster path.
		if w.controlBase == 0 {
			return 0
		}
		if w.rate*w.saturatedBase.Seconds() < 4*maxMailPlain {
			// RC19 field download initially had a measured 2.85 MB/s rate
			// and 300 ms full round but no pacing. Smooth the discovery
			// flight earlier only on measured, independently healthy paths.
			if w.rate >= 2_500_000 && w.saturatedBase <= 350*time.Millisecond &&
				w.rate*w.saturatedBase.Seconds() >= 2*maxMailPlain && w.freshControl(now) &&
				w.controlRTT <= w.controlBase+max(45*time.Millisecond, w.controlBase/2) {
				return w.homePacingCeiling(w.rate * 1.20)
			}
			return 0
		}
		return w.homePacingCeiling(w.rate * w.discoveryGain(now, 1.30))
	}
	if now.Before(w.controlSlowUntil) && !now.Before(w.queueGuardUntil) && w.recovery.probeCap > w.rate &&
		w.freshControl(now) && !now.Before(w.recovery.progress) && now.Sub(w.recovery.progress) <= 750*time.Millisecond {
		return min(w.recovery.probeCap, w.rate*receiptProbeGain)
	}
	gain := 1.25
	if now.Before(w.controlSlowUntil) || now.Before(w.queueGuardUntil) {
		gain = 1
	}
	return w.homePacingCeiling(w.rate * w.discoveryGain(now, gain))
}

func (p *bulkPacer) ready(n int, rate float64, now time.Time) bool {
	return p.readyLimit(n, rate, now, maxMailPlain)
}

func (p *bulkPacer) readyLimit(n int, rate float64, now time.Time, plain int) bool {
	if rate <= 0 {
		p.started, p.bytes = time.Time{}, 0
		return true
	}
	// Even a full DATA container must give way to the slow-path
	// quantum. Active queue guards also prevent batch expansion.
	if rate < 2_500_000 {
		plain = maxMailPlain
	}
	// A 256 KiB quantum occupies a 5 Mbps link for at least 419 ms
	// before MIME encoding. Allow a full framed record to make progress.
	const record = maxPayload + 1024
	if rate < 1_900_000 {
		plain = max(n, record)
	} else if p.guarded && rate < 6_000_000 {
		// During guarded delivery, halve long bursts without paying for
		// one APPEND per full record. Faster paths keep the normal batch.
		plain = 2 * record
	}
	quantum := max(plain, min(4*plain, int(rate*0.008)))
	interval := time.Duration(float64(p.bytes) / rate * float64(time.Second))
	if p.started.IsZero() {
		p.started, p.bytes = now, 0
	} else if deadline := p.started.Add(interval); !now.Before(deadline) &&
		(p.bytes+n > quantum || now.Sub(deadline) > 5*time.Millisecond) {
		// During a late wake, the first few records may each fit the
		// scheduling remainder. Resetting bytes on each such record
		// gives the same burst a partial second MIME publication.
		// Keep the fractional scheduling remainder across dispatcher ticks.
		// Starting each burst at the late wake rounds every interval upward
		// and can systematically depress the measured delivery rate. Bound
		// carry to one tick so idle time cannot accumulate a burst of credit.
		if floor := now.Add(-5 * time.Millisecond); deadline.Before(floor) {
			deadline = floor
		}
		p.started, p.bytes = deadline, 0
	}
	if p.bytes+n <= quantum {
		return true
	}
	p.deferrals++
	return false
}

func (p *bulkPacer) admitted(n int) {
	if !p.started.IsZero() {
		p.bytes += n
	}
}

// Back off excess probe gain before the harder guard trips, but only when
// both independently observed paths are inflating. Leave the existing guard,
// full-flight bound and measured healthy upload gain unchanged.
func (w *deliveryWindow) discoveryGain(now time.Time, gain float64) float64 {
	if gain <= 1 || w.rate < 2_500_000 || !w.freshControl(now) || !w.freshBulk(now) {
		return gain
	}
	baseline := max(w.base, w.saturatedBase)
	if w.controlRTT > w.controlBase+max(45*time.Millisecond, w.controlBase/3) &&
		w.bulkRTT > baseline+max(80*time.Millisecond, baseline/4) {
		return min(gain, 1.05)
	}
	return gain
}
