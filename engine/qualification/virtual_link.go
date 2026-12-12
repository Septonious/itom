package qualification

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math/bits"
	"sort"
	"time"
)

// VirtualLink is a deterministic fixture oracle, not the production estimator,
// a TCP stack, or a wall-clock shaper. It accounts for finite shared directional
// serialization, time-varying service, symmetric modeled propagation and
// operation-level loss. All time is virtual; no sockets or timers are created.
// LossPPM here applies to whole submitted fixture units, not TCP packet loss.
type VirtualLink struct {
	phases   []LinkPhase
	duration time.Duration
	seed     int64
	next     [2]time.Duration
	lastAt   time.Duration
	lastID   uint64
}

type Direction uint8

const (
	Up Direction = iota
	Down
)

type LinkResult struct {
	ID                         uint64
	Bytes                      uint64
	Start, Serialized, Arrival time.Duration
	Dropped, Incomplete        bool
}

func NewVirtualLink(s Scenario) (*VirtualLink, error) {
	if e := s.Validate(); e != nil {
		return nil, e
	}
	return &VirtualLink{phases: append([]LinkPhase(nil), s.Phases...), duration: s.Duration, seed: s.Seed}, nil
}
func (v *VirtualLink) phase(at time.Duration) int {
	return sort.Search(len(v.phases), func(i int) bool { return v.phases[i].At > at }) - 1
}
func ceilDiv(n, d uint64) uint64 { return n/d + boolInt(n%d != 0) }
func boolInt(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}
func serviceBits(rate uint64, d time.Duration) uint64 {
	hi, lo := bits.Mul64(rate, uint64(d))
	q, _ := bits.Div64(hi, lo, uint64(time.Second))
	return q
}
func (v *VirtualLink) lost(id uint64, dir Direction, ppm uint32) bool {
	if ppm == 0 {
		return false
	}
	if ppm == 1_000_000 {
		return true
	}
	var b [17]byte
	binary.LittleEndian.PutUint64(b[:8], uint64(v.seed))
	binary.LittleEndian.PutUint64(b[8:16], id)
	b[16] = byte(dir)
	h := sha256.Sum256(b[:])
	return binary.LittleEndian.Uint64(h[:8])%1_000_000 < uint64(ppm)
}

// Submit accepts globally ordered events with increasing IDs. Different flows
// share one serialization cursor per direction. A drop still spends its wire
// service; an outage consumes time but no service bits. Per-phase fractional
// bits are conservatively rounded down at boundaries.
func (v *VirtualLink) Submit(id uint64, at time.Duration, dir Direction, n uint64) (LinkResult, error) {
	return v.SubmitKeyed(id, id, at, dir, n)
}

// SubmitKeyed separates physical submission order from a stable loss draw.
// Matched workloads should use the same nonzero key for a logical hop, even
// when unrelated traffic changes its position in the FIFO. The phase at
// serialization still determines the probability applied to the draw.
func (v *VirtualLink) SubmitKeyed(id, key uint64, at time.Duration, dir Direction, n uint64) (LinkResult, error) {
	r := LinkResult{ID: id, Bytes: n}
	if key == 0 || id == 0 || id <= v.lastID || at < 0 || at < v.lastAt || at >= v.duration || dir > Down || n == 0 || n > 64<<20 {
		return r, errors.New("invalid fixture event")
	}
	v.lastAt = at
	v.lastID = id
	begin := max(at, v.next[dir])
	r.Start = begin
	remaining := n * 8
	cursor := begin
	for cursor < v.duration {
		i := v.phase(cursor)
		p := v.phases[i]
		boundary := v.duration
		if i+1 < len(v.phases) {
			boundary = v.phases[i+1].At
		}
		rate := p.UpBPS
		if dir == Down {
			rate = p.DownBPS
		}
		if rate == 0 {
			cursor = boundary
			continue
		}
		capacity := serviceBits(rate, boundary-cursor)
		if capacity >= remaining {
			elapsed := time.Duration(ceilDiv(remaining*uint64(time.Second), rate))
			cursor += elapsed
			v.next[dir] = cursor
			r.Serialized = cursor
			r.Arrival = cursor + p.RawRTT/2
			r.Dropped = v.lost(key, dir, p.LossPPM)
			r.Incomplete = r.Arrival > v.duration
			return r, nil
		}
		remaining -= capacity
		cursor = boundary
	}
	v.next[dir] = v.duration
	r.Serialized = v.duration
	r.Incomplete = true
	return r, nil
}
