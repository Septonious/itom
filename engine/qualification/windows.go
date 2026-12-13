package qualification

import (
	"errors"
	"math"
	"time"
)

// Arrival is an increment of unique, independently verified sink bytes
// in one direction. Multiple deliveries can share the same local offset.
// Absence of events counts as zero service. Check completeness separately.
type Arrival struct {
	At    time.Duration
	Bytes uint64
}

// MinimumWindow returns the earliest start and fewest delivered bytes
// across all half-open windows of width within [from,until). Use sorted
// sink timestamps on one clock. Ramp and drain events are ignored.
//
// Between two departures from the left edge, the sum can only increase.
// Test the first start and one nanosecond after each distinct departing
// timestamp. At that start, arrivals exactly one width later have entered.
// This is linear in delivery events and requires no grid or scratch space.
func MinimumWindow(from, until, width time.Duration, arrivals []Arrival) (time.Duration, uint64, error) {
	if from < 0 || until <= from || width <= 0 || width > until-from {
		return 0, 0, errors.New("invalid delivery window")
	}
	left := 0
	var total uint64
	for i, a := range arrivals {
		if a.At < 0 || (i > 0 && a.At < arrivals[i-1].At) || a.Bytes == 0 || a.Bytes > math.MaxUint64-total {
			return 0, 0, errors.New("invalid or overflowing arrival series")
		}
		total += a.Bytes
		if a.At < from {
			left++
		}
	}
	right := left
	start, best := from, from
	var sum uint64
	fewest := uint64(math.MaxUint64)
	for {
		for right < len(arrivals) && arrivals[right].At < start+width {
			sum += arrivals[right].Bytes
			right++
		}
		if sum < fewest {
			fewest, best = sum, start
		}
		if sum == 0 || arrivals[left].At >= until-width {
			return best, fewest, nil
		}
		start = arrivals[left].At + 1
		for left < right && arrivals[left].At < start {
			sum -= arrivals[left].Bytes
			left++
		}
	}
}
