package tunnel

import (
	"context"
	"errors"
	"time"

	"itom.local/engine/estimate"
	"itom.local/mailstream"
)

// EchoWindow contains verified phone-originated round trips, across all load
// levels. These are control observations, never a proxy for application goodput.
type EchoWindow struct {
	Replies, Timeouts, Uncertain         int
	MinMS, MedianMS, P95MS, P99MS, MaxMS float64
}

type echoHistory struct {
	start  time.Time
	timing *estimate.Timing
}

// record and snapshot run under the session owner's lock. Each Client has a
// private generation. A path change cannot donate its observations to a peer.
func (h *echoHistory) record(r mailstream.PathProbeResult) {
	if r.Completed.IsZero() || r.Token == 0 {
		return
	}
	if h.timing == nil {
		h.start = r.Started
		if h.start.IsZero() || h.start.After(r.Completed.Add(-r.RTT)) {
			h.start = r.Completed.Add(-r.RTT)
		}
		h.timing, _ = estimate.NewTiming(1, 1, 30*time.Second)
	}
	at := r.Completed.Sub(h.start)
	outcome := estimate.Measured
	elapsed := r.RTT
	if r.Err != nil || elapsed <= 0 {
		outcome = estimate.Ambiguous
		if errors.Is(r.Err, context.DeadlineExceeded) {
			outcome = estimate.Timeout
		}
		elapsed = 0
	}
	// The path estimator uses this single cohort for the adaptive echo. It
	// never contributes a synthetic idle or saturated delivery observation.
	_, _ = h.timing.Fold(estimate.Observation{Generation: 1, Kind: estimate.VerifiedDelivery, Direction: estimate.Upload, Phase: estimate.Loaded, Sequence: r.Token, At: at, Duration: elapsed, Outcome: outcome})
}

func (h *echoHistory) snapshot(now time.Time) EchoWindow {
	if h.timing == nil {
		return EchoWindow{}
	}
	model, err := h.timing.Model(now.Sub(h.start))
	if err != nil {
		return EchoWindow{}
	}
	v := model.Paths[0].Measurements[estimate.Upload][estimate.VerifiedDelivery][estimate.Loaded]
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	return EchoWindow{Replies: v.Count, Timeouts: v.Timeouts, Uncertain: v.Ambiguous, MinMS: ms(v.Min), MedianMS: ms(v.Median), P95MS: ms(v.P95), P99MS: ms(v.P99), MaxMS: ms(v.Max)}
}
