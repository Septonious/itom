package mailstream

// CompactDirectionWindow records the predicates actually used by the directional
// controller, before they are reset. Timing is local to the sending endpoint.
// DelayBuckets are <=100, <=200, <=300 and >300 ms. WaitingBytes is the
// instantaneous backlog at the end of the window, not a time average.
type CompactDirectionWindow struct {
	Index                  uint64  `json:"index"`
	AtUS                   int64   `json:"at_us"`
	MonoUS                 int64   `json:"mono_us"`
	ElapsedUS              int64   `json:"elapsed_us"`
	BackloggedUS           int64   `json:"backlogged_us"`
	WaitingBytes           int64   `json:"waiting_bytes"`
	PeerConsumedDelta      uint64  `json:"peer_consumed_delta"`
	RateBytesPerSecond     float64 `json:"rate_bytes_per_second"`
	DelaySamples           int     `json:"delay_samples"`
	DelayMaxUS             int64   `json:"delay_max_us"`
	DelayBuckets           [4]int  `json:"delay_buckets"`
	SlowSamples            int     `json:"slow_samples"`
	WorkerBefore           int     `json:"worker_before"`
	WorkerAfter            int     `json:"worker_after"`
	WorkerMaximum          int     `json:"worker_maximum"`
	Pressure               int     `json:"pressure"`
	Stalled                int     `json:"stalled"`
	TrialBefore            bool    `json:"trial_before"`
	TrialAfter             bool    `json:"trial_after"`
	HoldBeforeUS           int64   `json:"hold_before_us"`
	GrantDemandRemainingUS int64   `json:"grant_demand_remaining_us"`
	Cellular               bool    `json:"cellular"`
	BlockReason            string  `json:"block_reason"`
	WorkerAction           string  `json:"worker_action"`
}

// Only the session owner mutates the ring. It lives on the link so bearer
// resets do not erase previously recorded windows.
type compactDirectionWindowRing struct {
	windows [64]CompactDirectionWindow
	count   uint64
}

func (r *compactDirectionWindowRing) add(w CompactDirectionWindow) {
	r.count++
	w.Index = r.count
	r.windows[(r.count-1)%uint64(len(r.windows))] = w
}

func (r *compactDirectionWindowRing) snapshot() []CompactDirectionWindow {
	n := min(r.count, uint64(len(r.windows)))
	out := make([]CompactDirectionWindow, 0, n)
	for i := r.count - n; i < r.count; i++ {
		out = append(out, r.windows[i%uint64(len(r.windows))])
	}
	return out
}
