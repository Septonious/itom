package estimate

import "time"

// NetworkModel is a generation-consistent, independent value snapshot. The
// owner folds existing observations and samples; no active measurement is
// generated. Timing and capacity remain distinct evidence sources.
type NetworkModel struct {
	Generation uint64
	At         time.Duration
	Timing     Model
	Capacity   CapacityModel
}

// Estimator owns both passive components. Like Timing and Capacity, it is
// scheduler-owned and is not safe for concurrent calls.
type Estimator struct {
	timing   *Timing
	capacity *Capacity
}

func NewEstimator(generation uint64, paths int, ttl, minWindow, maxWindow time.Duration) (*Estimator, error) {
	// Validate capacity configuration first, avoiding allocating the larger
	// timing histories for an invalid sampling configuration.
	c, err := NewCapacity(generation, paths, ttl, minWindow, maxWindow)
	if err != nil {
		return nil, err
	}
	t, err := NewTiming(generation, paths, ttl)
	if err != nil {
		return nil, err
	}
	return &Estimator{timing: t, capacity: c}, nil
}
func (e *Estimator) Fold(o Observation) (bool, error)           { return e.timing.Fold(o) }
func (e *Estimator) FoldCounters(s CounterSample) (bool, error) { return e.capacity.Fold(s) }
func (e *Estimator) Reset(generation uint64) error {
	if generation <= e.timing.generation || generation <= e.capacity.generation {
		return ErrObservation
	}
	// Both reset operations only reject non-increasing generations, which were
	// checked above. Neither operation performs external work.
	if err := e.timing.Reset(generation); err != nil {
		return err
	}
	return e.capacity.Reset(generation)
}

// Model makes a fresh independent snapshot, safe to retain across ticks.
func (e *Estimator) Model(now time.Duration) (NetworkModel, error) {
	var m NetworkModel
	err := e.ModelInto(now, &m)
	return m, err
}

// ModelInto overwrites a caller-owned snapshot. A zero value is valid.
// Same-sized path slices are reused. Do not retain or publish aliases
// across calls. Use Model if earlier snapshots must remain independent.
// On error neither the destination nor either clock changes.
func (e *Estimator) ModelInto(now time.Duration, dst *NetworkModel) error {
	if dst == nil || now < 0 || now < e.timing.last || now < e.timing.lastModel || now < e.capacity.last || now < e.capacity.lastModel {
		return ErrObservation
	}
	t := e.timing.modelAt(now, dst.Timing.Paths)
	c := e.capacity.modelAt(now, dst.Capacity.Paths)
	*dst = NetworkModel{Generation: t.Generation, At: now, Timing: t, Capacity: c}
	return nil
}
