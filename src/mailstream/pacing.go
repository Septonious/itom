package mailstream

import "time"

// Pace measured bulk delivery in MIME-sized bursts. Pacing individual packets
// would leave the APPEND actors publishing many small, expensive containers.
// Initial/unmeasured flights and the independent control carrier are unchanged.
// All state belongs to Session.mu; no additional queue or storage is allocated.
type bulkPacer struct {
	started             time.Time
	bytes               int
	deferrals           uint64
	guarded             bool
	homeQualified       bool
	admittedWireBytes   uint64
	pacedWireBytes      uint64
	homeCappedWireBytes uint64
}

func (w *deliveryWindow) pacingRate(now time.Time) float64 {
	rate, _ := w.pacingDecision(now)
	return rate
}

// Return the actual admission rate and whether the home ceiling reduced it.
// This shares the existing controller math, never trains or modifies it.
func (w *deliveryWindow) pacingDecision(now time.Time) (float64, bool) {
	// Keep the qualified startup and slow-provider behavior. Smooth publication
	// only after independent control receipts expose shared-link queueing. Keep
	// that burst smooth until idle; cycling it off mid-transfer refills the queue.
	if !w.adaptive || w.rate <= 0 || w.saturatedBase == 0 {
		return 0, false
	}
	if !w.pacer.guarded {
		// A fast round qualified earlier in this burst remains paced even if
		// a sparse receipt interval crosses the four-container threshold.
		if w.homeBudgetActive() {
			return w.capDecision(w.rate * 1.30)
		}
		// Once multiple MIME containers fit in a measured flight, a burst
		// of compressed receipts must not release the whole flight at once.
		// Retain headroom to discover bandwidth on a faster path.
		if w.controlBase == 0 || w.rate*w.saturatedBase.Seconds() < 4*maxMailPlain {
			return 0, false
		}
		return w.capDecision(w.rate * 1.30)
	}
	gain := 1.25
	if now.Before(w.controlSlowUntil) {
		gain = 1
	}
	return w.capDecision(w.rate * gain)
}

func (p *bulkPacer) ready(n int, rate float64, now time.Time) bool {
	if rate <= 0 {
		p.started, p.bytes = time.Time{}, 0
		return true
	}
	interval := time.Duration(float64(p.bytes) / rate * float64(time.Second))
	if p.started.IsZero() {
		p.started, p.bytes = now, 0
	} else if deadline := p.started.Add(interval); !now.Before(deadline) {
		// Keep the fractional scheduling remainder across dispatcher ticks.
		// Starting each burst at the late wake rounds every interval upward
		// and can systematically depress the measured delivery rate. Bound
		// carry to one tick so idle time cannot accumulate a burst of credit.
		if floor := now.Add(-5 * time.Millisecond); deadline.Before(floor) {
			deadline = floor
		}
		p.started, p.bytes = deadline, 0
	}
	quantum := max(maxMailPlain, min(4*maxMailPlain, int(rate*0.008)))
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

func (w *deliveryWindow) capDecision(requested float64) (float64, bool) {
	rate := w.homePacingCeiling(requested)
	return rate, rate < requested
}

// Count only successfully admitted bulk wire bytes, including retries, not
// offered bytes or verified application goodput. The classification is the
// decision captured immediately before the corresponding send.
func (p *bulkPacer) observeAdmission(n int, rate float64, capped bool) {
	p.admittedWireBytes += uint64(n)
	if rate > 0 {
		p.pacedWireBytes += uint64(n)
	}
	if capped {
		p.homeCappedWireBytes += uint64(n)
	}
}
