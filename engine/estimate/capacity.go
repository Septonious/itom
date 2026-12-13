package estimate

import (
	"errors"
	"math/bits"
	"time"
)

var ErrCapacity = errors.New("invalid capacity observation")

// Counters are cumulative within one generation and one measurement scope.
// DeliveredBytes is unique receiver-verified useful bytes, not APPEND bytes,
// receipts counted twice, retransmissions or attempted sends. WireBytes counts
// physical bytes, including retries, at the same local measurement boundary.
// Completed counts unique verified messages by literal size. The owner must
// deduplicate before incrementing counters; this module validates deltas.
type Counters struct {
	DeliveredBytes, WireBytes uint64
	Completed                 SizeMix
	// Sum of complete literal lengths by cohort, including headers.
	// This is not a physical-wire counter. Unknown-size sums must be zero.
	CompletedLiteralBytes SizeMix
}

// CounterSample marks a complete observation interval ending at At. Busy must
// mean that eligible work was offered throughout the interval, not merely a
// nonempty queue at the end. Application-credit-starved and idle intervals
// must set Busy=false. The first sample only establishes a baseline.
// Pending, InFlight and Window are instantaneous and intentionally distinct.
type CounterSample struct {
	Generation                uint64
	Path                      int
	Direction                 Direction
	At                        time.Duration
	Totals                    Counters
	Busy                      bool
	Pending, InFlight, Window uint64
}

type RateWindow struct {
	State                  State
	Start, End, Age        time.Duration
	UsefulBPS, WireBPS     uint64
	UsefulBytes, WireBytes uint64
	Mix                    SizeMix
	LiteralBytesBySize     SizeMix
	Busy                   bool
}

type CapacityPath struct {
	Observed, Saturated       RateWindow
	Pending, InFlight, Window uint64
	QueueState                State
	// QueueAge is elapsed local time since the last accepted counter sample.
	// It is meaningful only when QueueState is not Unknown.
	QueueAge time.Duration
}

type capacityTrack struct {
	initialized         bool
	last                CounterSample
	observed, saturated RateWindow
}

type Capacity struct {
	generation                uint64
	tracks                    [][directions]capacityTrack
	ttl, minWindow, maxWindow time.Duration
	last, lastModel           time.Duration
}

type CapacityModel struct {
	Generation uint64
	// Saturated windows are achieved busy-window rates, not a physical ceiling.
	// Path scopes are independent. Do not sum saturated estimates for paths
	// sharing a bottleneck. Use an independently sampled aggregate scope.
	Paths [][directions]CapacityPath
}

func NewCapacity(generation uint64, paths int, ttl, minWindow, maxWindow time.Duration) (*Capacity, error) {
	if generation == 0 || paths < 1 || paths > maxPaths || minWindow <= 0 || maxWindow < minWindow || ttl < maxWindow {
		return nil, ErrCapacity
	}
	return &Capacity{generation: generation, tracks: make([][directions]capacityTrack, paths), ttl: ttl, minWindow: minWindow, maxWindow: maxWindow}, nil
}

func (c *Capacity) Reset(generation uint64) error {
	if generation <= c.generation {
		return ErrCapacity
	}
	clear(c.tracks)
	c.generation = generation
	c.last = 0
	c.lastModel = 0
	return nil
}

// bps uses integer arithmetic and rejects values that cannot fit uint64.
func bps(n uint64, d time.Duration) (uint64, bool) {
	if d <= 0 {
		return 0, false
	}
	hi, lo := bits.Mul64(n, 8*uint64(time.Second))
	div := uint64(d)
	if hi >= div {
		return 0, false
	}
	q, _ := bits.Div64(hi, lo, div)
	return q, true
}

func (c *Capacity) Fold(s CounterSample) (bool, error) {
	if s.Generation < c.generation {
		return false, nil
	}
	if s.Generation != c.generation || s.Path < 0 || s.Path >= len(c.tracks) || s.Direction >= directions || s.At < 0 {
		return false, ErrCapacity
	}
	for i, n := range s.Totals.Completed {
		if !validLiteralTotals(n, s.Totals.CompletedLiteralBytes[i], SizeClass(i)) {
			return false, ErrCapacity
		}
	}
	p := &c.tracks[s.Path][s.Direction]
	if p.initialized {
		old := p.last
		if s.At == old.At && s == old {
			return false, nil
		}
		if s.At <= old.At || s.Totals.DeliveredBytes < old.Totals.DeliveredBytes || s.Totals.WireBytes < old.Totals.WireBytes {
			return false, ErrCapacity
		}
		var mix, literalBytes SizeMix
		for i, n := range s.Totals.Completed {
			if n < old.Totals.Completed[i] || s.Totals.CompletedLiteralBytes[i] < old.Totals.CompletedLiteralBytes[i] {
				return false, ErrCapacity
			}
			mix[i] = n - old.Totals.Completed[i]
			literalBytes[i] = s.Totals.CompletedLiteralBytes[i] - old.Totals.CompletedLiteralBytes[i]
			if !validLiteralTotals(mix[i], literalBytes[i], SizeClass(i)) {
				return false, ErrCapacity
			}
		}
		d := s.At - old.At
		// Short intervals are rejected, not coalesced, because Busy describes the
		// interval since the last accepted sample. The caller owns sampling cadence.
		if d < c.minWindow {
			return false, ErrCapacity
		}
		if d <= c.maxWindow {
			useful, wire := s.Totals.DeliveredBytes-old.Totals.DeliveredBytes, s.Totals.WireBytes-old.Totals.WireBytes
			u, ok := bps(useful, d)
			w, ok2 := bps(wire, d)
			if !ok || !ok2 {
				return false, ErrCapacity
			}
			p.observed = RateWindow{State: Fresh, Start: old.At, End: s.At, UsefulBPS: u, WireBPS: w, UsefulBytes: useful, WireBytes: wire, Mix: mix, LiteralBytesBySize: literalBytes, Busy: s.Busy}
			// Zero verified useful delivery is evidence of no progress, not a
			// positive capacity estimate. Keep it visible to the controller.
			if s.Busy {
				p.saturated = p.observed
			}
		} else {
			// No inference over an unobserved gap; do not extend stale evidence.
			p.observed = RateWindow{}
			p.saturated = RateWindow{}
		}
	}
	p.initialized = true
	p.last = s
	if s.At > c.last {
		c.last = s.At
	}
	return true, nil
}

func ageWindow(w RateWindow, now, ttl time.Duration) RateWindow {
	if w.State == Unknown {
		return w
	}
	w.Age = now - w.End
	if w.Age > ttl {
		w.State = Stale
	}
	return w
}
func (c *Capacity) Model(now time.Duration) (CapacityModel, error) {
	if now < 0 || now < c.last || now < c.lastModel {
		return CapacityModel{}, ErrCapacity
	}
	return c.modelAt(now, nil), nil
}

// modelAt assumes a validated clock. Empty tracks must replace old data.
func (c *Capacity) modelAt(now time.Duration, dst [][directions]CapacityPath) CapacityModel {
	c.lastModel = now
	if len(dst) != len(c.tracks) {
		dst = make([][directions]CapacityPath, len(c.tracks))
	}
	m := CapacityModel{Generation: c.generation, Paths: dst}
	for i := range c.tracks {
		for d := Direction(0); d < directions; d++ {
			p := &c.tracks[i][d]
			if !p.initialized {
				m.Paths[i][d] = CapacityPath{}
				continue
			}
			q := Fresh
			if now-p.last.At > c.ttl {
				q = Stale
			}
			m.Paths[i][d] = CapacityPath{Observed: ageWindow(p.observed, now, c.ttl), Saturated: ageWindow(p.saturated, now, c.ttl), Pending: p.last.Pending, InFlight: p.last.InFlight, Window: p.last.Window, QueueState: q, QueueAge: now - p.last.At}
		}
	}
	return m
}
