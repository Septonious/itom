// Package estimate contains the passive measurement boundary. It neither
// performs I/O nor makes transport policy decisions. Timing observations are
// distinct from capacity, queue, and account-allocation observations.
package estimate

import (
	"errors"
	"slices"
	"time"
)

const (
	maxPaths    = 32
	history     = 128
	dedupWindow = 256
)

var ErrObservation = errors.New("invalid passive timing observation")

type Direction uint8

const (
	Upload Direction = iota
	Download
	directions
)

type Kind uint8

const (
	AppendCompletion Kind = iota
	ReadCompletion
	VerifiedDelivery
	kinds
)

type Phase uint8

const (
	Idle Phase = iota
	Loaded
	phases
)

type Outcome uint8

const (
	Measured Outcome = iota
	Ambiguous
	Timeout
)

// Observation is a locally measured, completed operation. Sequence is a
// positive, locally assigned, nonwrapping identifier within a path, direction,
// kind and generation. At is an offset on a single local monotonic clock;
// Duration must already have been measured by the same clock. A report from
// a peer must be timestamped locally; peer wall clocks are never subtracted.
// Unknown or ambiguous timing must not be encoded as zero measured latency.
type Observation struct {
	Generation   uint64
	Path         int
	Direction    Direction
	Kind         Kind
	Phase        Phase
	Sequence     uint64
	At, Duration time.Duration
	Outcome      Outcome
	// LiteralBytes is the complete message literal length (headers included).
	// Zero means the size is unavailable. It never means an empty message.
	LiteralBytes uint64
}

type sample struct {
	at, duration time.Duration
	literalBytes uint32
	outcome      Outcome
}
type historyRing struct {
	data           [history]sample
	n, next        int
	everMeasured   bool
	latestMeasured time.Duration
}

func (r *historyRing) add(s sample) {
	if s.outcome == Measured {
		if !r.everMeasured || s.at > r.latestMeasured {
			r.latestMeasured = s.at
		}
		r.everMeasured = true
	}
	r.data[r.next] = s
	r.next = (r.next + 1) % history
	if r.n < history {
		r.n++
	}
}

type timingPath struct {
	seen   [dedupWindow]uint64
	high   uint64
	phase  [phases]historyRing
	bySize [sizeClasses][phases]historyRing
}

func (p *timingPath) remember(seq uint64) bool {
	if p.high >= dedupWindow && seq <= p.high-dedupWindow {
		return false
	}
	index := seq % dedupWindow
	if p.seen[index] == seq {
		return false
	}
	p.seen[index] = seq
	if seq > p.high {
		p.high = seq
	}
	return true
}

type path struct{ direction [directions][kinds]timingPath }

// Timing is scheduler-owned, not concurrency-safe. A single owner must call
// Fold, Reset and Model, as in the estimator contract. The hot path uses fixed
// storage and no allocation. Bounded histories evict the oldest arrival;
// completions outside the sequence window are ignored rather than counted
// twice. This is diagnostic deduplication, not protocol replay protection.
type Timing struct {
	generation uint64
	paths      []path
	ttl        time.Duration
	last       time.Duration
	lastModel  time.Duration
}

func NewTiming(generation uint64, paths int, ttl time.Duration) (*Timing, error) {
	if generation == 0 || paths <= 0 || paths > maxPaths || ttl <= 0 {
		return nil, ErrObservation
	}
	return &Timing{generation: generation, paths: make([]path, paths), ttl: ttl}, nil
}

// Reset clears old observations only on a strictly newer generation. Reusing
// an old generation is forbidden even when no samples have been recorded.
func (t *Timing) Reset(generation uint64) error {
	if generation <= t.generation {
		return ErrObservation
	}
	clear(t.paths)
	t.generation = generation
	t.last = 0
	t.lastModel = 0
	return nil
}

// Fold returns accepted=false for a duplicate or old-generation observation.
// Future generations require an explicit reset. Ambiguous and timed-out
// operations contribute counts, never latency samples. No operation creates
// another observation or any network activity.
func (t *Timing) Fold(o Observation) (accepted bool, err error) {
	if o.Generation < t.generation {
		return false, nil
	}
	if o.Generation != t.generation || o.Path < 0 || o.Path >= len(t.paths) || o.Direction >= directions || o.Kind >= kinds || o.Phase >= phases || o.Sequence == 0 || o.At < 0 || o.Outcome > Timeout || o.LiteralBytes > MaxLiteralBytes {
		return false, ErrObservation
	}
	if o.Outcome == Measured {
		if o.Duration <= 0 || o.Duration > o.At {
			return false, ErrObservation
		}
	} else if o.Duration != 0 {
		return false, ErrObservation
	}
	p := &t.paths[o.Path].direction[o.Direction][o.Kind]
	if !p.remember(o.Sequence) {
		return false, nil
	}
	s := sample{at: o.At, duration: o.Duration, literalBytes: uint32(o.LiteralBytes), outcome: o.Outcome}
	p.phase[o.Phase].add(s)
	p.bySize[ClassifyLiteral(o.LiteralBytes)][o.Phase].add(s)
	if o.At > t.last {
		t.last = o.At
	}
	return true, nil
}

type State uint8

const (
	Unknown State = iota
	Stale
	Fresh
)

type Distribution struct {
	State                                              State
	Count, Ambiguous, Timeouts                         int
	Min, Median, P95, P99, Max, Age                    time.Duration
	KnownSizes                                         int
	MinLiteralBytes, MeanLiteralBytes, MaxLiteralBytes uint64
}

type PathTiming struct {
	// Index by Direction, Kind and Phase respectively. Separate storage and
	// read timings must never be treated as an end-to-end RTT estimate.
	Measurements [directions][kinds][phases]Distribution
	// Separate comparable message-size cohorts; aggregate remains diagnostic.
	BySize [directions][kinds][sizeClasses][phases]Distribution
}
type Model struct {
	Generation uint64
	Paths      []PathTiming
}

// Model returns an independent snapshot. Work is bounded by the fixed history
// and path limits. It uses no timers; freshness is evaluated on caller time.
func (t *Timing) Model(now time.Duration) (Model, error) {
	if now < 0 || now < t.last || now < t.lastModel {
		return Model{}, ErrObservation
	}
	return t.modelAt(now, nil), nil
}

// modelAt assumes a validated snapshot clock and overwrites every cohort.
func (t *Timing) modelAt(now time.Duration, dst []PathTiming) Model {
	t.lastModel = now
	if len(dst) != len(t.paths) {
		dst = make([]PathTiming, len(t.paths))
	}
	m := Model{Generation: t.generation, Paths: dst}
	for i := range t.paths {
		for d := Direction(0); d < directions; d++ {
			for k := Kind(0); k < kinds; k++ {
				for ph := Phase(0); ph < phases; ph++ {
					m.Paths[i].Measurements[d][k][ph] = summarize(&t.paths[i].direction[d][k].phase[ph], now, t.ttl)
					for c := SizeClass(0); c < sizeClasses; c++ {
						m.Paths[i].BySize[d][k][c][ph] = summarize(&t.paths[i].direction[d][k].bySize[c][ph], now, t.ttl)
					}
				}
			}
		}
	}
	return m
}

func summarize(r *historyRing, now, ttl time.Duration) Distribution {
	if r.n == 0 {
		return Distribution{}
	}
	var d Distribution
	var values [history]time.Duration
	var literalTotal uint64
	for i := 0; i < r.n; i++ {
		s := r.data[i]
		if now-s.at > ttl {
			continue
		}
		switch s.outcome {
		case Measured:
			// Report the newest sample actually retained in this distribution,
			// including when an out-of-order callback has evicted a newer one.
			if d.Count == 0 || now-s.at < d.Age {
				d.Age = now - s.at
			}
			values[d.Count] = s.duration
			d.Count++
			if s.literalBytes > 0 {
				n := uint64(s.literalBytes)
				if d.KnownSizes == 0 || n < d.MinLiteralBytes {
					d.MinLiteralBytes = n
				}
				d.MaxLiteralBytes = max(d.MaxLiteralBytes, n)
				literalTotal += n
				d.KnownSizes++
			}
		case Ambiguous:
			d.Ambiguous++
		case Timeout:
			d.Timeouts++
		}
	}
	if d.Count == 0 && r.everMeasured {
		d.Age = now - r.latestMeasured
		d.State = Stale
	}
	if d.Count == 0 {
		return d
	}
	d.State = Fresh
	if d.KnownSizes > 0 {
		d.MeanLiteralBytes = literalTotal / uint64(d.KnownSizes)
	}
	a := values[:d.Count]
	slices.Sort(a)
	// Nearest rank matches the qualification RTT percentile definition.
	d.Min = a[0]
	d.Median = a[(len(a)+1)/2-1]
	d.P95 = a[(95*len(a)+99)/100-1]
	d.P99 = a[(99*len(a)+99)/100-1]
	d.Max = a[len(a)-1]
	return d
}
