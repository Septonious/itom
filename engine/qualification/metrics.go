// Package qualification contains independent, receiver-based acceptance metrics.
package qualification

import (
	"errors"
	"math"
	"sort"
	"time"
)

type Distribution struct {
	Count                      int
	Min, Median, P95, P99, Max time.Duration
}

// RTT uses nearest-rank percentiles. Missing probes remain failures, not zero RTT.
func RTT(samples []time.Duration) (Distribution, error) {
	if len(samples) == 0 {
		return Distribution{}, errors.New("missing RTT samples")
	}
	a := append([]time.Duration(nil), samples...)
	for _, v := range a {
		if v <= 0 {
			return Distribution{}, errors.New("invalid RTT sample")
		}
	}
	sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
	rank := func(p float64) time.Duration { return a[int(math.Ceil(p*float64(len(a))))-1] }
	return Distribution{len(a), a[0], rank(.5), rank(.95), rank(.99), a[len(a)-1]}, nil
}

// Trial records verified sink bytes and complete probe coverage in a fixed window.
type Trial struct {
	Source, Fixture                 string
	Seed                            int64
	Window                          time.Duration
	Upload, Download                uint64
	RTTs                            []time.Duration
	ExpectedProbes, IntegrityErrors int
	Ramp                            time.Duration
}
type Limits struct {
	MinMbps                float64
	Median, P95, Max, Ramp time.Duration
	Repeats                int
}
type Verdict struct {
	UpMbps, DownMbps float64
	RTT              Distribution
	Failures         []string
}

func Evaluate(t Trial, l Limits) Verdict {
	v := Verdict{}
	fail := func(s string) { v.Failures = append(v.Failures, s) }
	if t.Source == "" || t.Fixture == "" {
		fail("missing provenance")
	}
	if t.Window <= 0 {
		fail("invalid measurement window")
	} else {
		v.UpMbps = float64(t.Upload) * 8 / t.Window.Seconds() / 1e6
		v.DownMbps = float64(t.Download) * 8 / t.Window.Seconds() / 1e6
	}
	if l.MinMbps <= 0 || math.IsNaN(l.MinMbps) || math.IsInf(l.MinMbps, 0) || l.Median <= 0 || l.P95 <= 0 || l.Max <= 0 || l.Ramp <= 0 {
		fail("invalid gate")
	}
	if v.UpMbps < l.MinMbps || v.DownMbps < l.MinMbps {
		fail("receiver goodput")
	}
	if t.ExpectedProbes <= 0 || len(t.RTTs) != t.ExpectedProbes {
		fail("incomplete probes")
	}
	if t.IntegrityErrors != 0 {
		fail("integrity")
	}
	d, e := RTT(t.RTTs)
	if e != nil {
		fail(e.Error())
	} else {
		v.RTT = d
		if d.Median >= l.Median || d.P95 >= l.P95 || d.Max > l.Max {
			fail("RTT gate")
		}
	}
	if t.Ramp < 0 || t.Ramp > l.Ramp {
		fail("ramp gate")
	}
	return v
}

// Repeated requires independent seeds and all trials passing. No averaging away
// a bad run; fixture and source must remain the same for the candidate group.
func Repeated(ts []Trial, l Limits) error {
	if l.Repeats < 1 || len(ts) < l.Repeats {
		return errors.New("insufficient repeats")
	}
	seen := map[int64]bool{}
	for _, t := range ts {
		if t.Source != ts[0].Source || t.Fixture != ts[0].Fixture || seen[t.Seed] {
			return errors.New("unmatched or repeated trial")
		}
		seen[t.Seed] = true
		if len(Evaluate(t, l).Failures) != 0 {
			return errors.New("a trial failed")
		}
	}
	return nil
}

// MatchedPair checks that a comparison uses independently identified engines
// on identical fixtures, seed, measurement window, and requested probe count.
// A historical run may fail the performance gate, but never the evidence gate.
func MatchedPair(baseline, candidate Trial) error {
	if baseline.Source == "" || candidate.Source == "" || baseline.Source == candidate.Source {
		return errors.New("missing or identical engine identities")
	}
	if baseline.Fixture == "" || baseline.Fixture != candidate.Fixture || baseline.Seed != candidate.Seed || baseline.Window != candidate.Window || baseline.ExpectedProbes != candidate.ExpectedProbes {
		return errors.New("unmatched trial parameters")
	}
	for _, t := range []Trial{baseline, candidate} {
		if t.Window <= 0 || t.ExpectedProbes <= 0 || len(t.RTTs) != t.ExpectedProbes || t.IntegrityErrors != 0 {
			return errors.New("incomplete comparative evidence")
		}
		if _, e := RTT(t.RTTs); e != nil {
			return e
		}
	}
	return nil
}
