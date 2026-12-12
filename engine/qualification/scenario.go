package qualification

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

// LinkPhase declares the synthetic environment, not a measured result. The
// runner must apply these conditions and report its observed fixture behavior.
// A zero rate is an explicit outage in that direction.
type LinkPhase struct {
	At                 time.Duration
	RawRTT, StoreDelay time.Duration
	UpBPS, DownBPS     uint64
	LossPPM            uint32
}

// Scenario is a versioned, deterministic input to a future local runner.
// Every phase, workload schedule and seed participates in its identity.
// The runner must separately bind SourceSHA to an actual built artifact.
type Scenario struct {
	Version                         int
	Name                            string
	Duration, Step, Warmup, Sliding time.Duration
	Seed                            int64
	Accounts                        int
	Phases                          []LinkPhase
	Probes                          []ProbeSpec
}

func (s Scenario) Validate() error {
	if s.Version != 1 || !validEvidenceLabel(s.Name) || s.Duration <= 0 || s.Duration > maxEvidenceDuration || s.Step <= 0 || s.Duration%s.Step != 0 || s.Duration/s.Step > maxEvidenceRecords || s.Warmup < 0 || s.Warmup%s.Step != 0 || s.Warmup >= s.Duration || s.Sliding <= 0 || s.Sliding%s.Step != 0 || s.Sliding > s.Duration-s.Warmup || s.Accounts < 1 || s.Accounts > 20 || len(s.Phases) == 0 || len(s.Phases) > maxEvidenceRecords || len(s.Probes) == 0 || len(s.Probes) > maxEvidenceRecords {
		return errors.New("invalid scenario dimensions")
	}
	for i, p := range s.Phases {
		if p.At < 0 || p.At >= s.Duration || p.At%s.Step != 0 || p.RawRTT < 0 || p.RawRTT > time.Minute || p.StoreDelay < 0 || p.StoreDelay > time.Minute || p.LossPPM > 1_000_000 || p.UpBPS > 100_000_000_000 || p.DownBPS > 100_000_000_000 || (i == 0 && p.At != 0) || (i > 0 && p.At <= s.Phases[i-1].At) {
			return errors.New("invalid link phase")
		}
	}
	seen := map[string]bool{}
	steady := 0
	for i, p := range s.Probes {
		if !validEvidenceLabel(p.ID) || seen[p.ID] || p.At < 0 || p.Deadline <= p.At || p.Deadline > s.Duration || (i > 0 && p.At < s.Probes[i-1].At) {
			return errors.New("invalid probe schedule")
		}
		seen[p.ID] = true
		if p.At >= s.Warmup {
			steady++
		}
	}
	if steady == 0 {
		return errors.New("no post-warmup probes")
	}
	return nil
}
func (s Scenario) SHA256() (string, error) {
	if e := s.Validate(); e != nil {
		return "", e
	}
	b, e := json.Marshal(s)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// VerifyScenario ties observations to the declared scenario and keeps a second
// report for the predeclared steady-state window. No failed warmup observation
// is dropped: the full trace is validated before slicing.
func VerifyScenario(s Scenario, e Evidence) (full, steady EvidenceReport, err error) {
	if err = matchScenario(s, e); err != nil {
		return full, steady, err
	}
	full, err = InspectEvidence(e, s.Sliding)
	if err != nil {
		return full, steady, err
	}
	steady, err = InspectEvidence(cutEvidence(e, s.Warmup), s.Sliding)
	return full, steady, err
}

func matchScenario(s Scenario, e Evidence) error {
	digest, err := s.SHA256()
	if err != nil {
		return err
	}
	if e.FixtureSHA != digest || e.Seed != s.Seed || e.Duration != s.Duration || e.Step != s.Step || len(e.Expected) != len(s.Probes) {
		return errors.New("scenario mismatch")
	}
	for i := range s.Probes {
		if s.Probes[i] != e.Expected[i] {
			return errors.New("scenario probe mismatch")
		}
	}
	return nil
}

// cutEvidence is called only after the complete original evidence was validated,
// with a nonnegative grid-aligned cut inside the observation window.
func cutEvidence(e Evidence, offset time.Duration) Evidence {
	cut := e
	cut.Duration -= offset
	cut.Expected = nil
	cut.Probes = nil
	cut.Intervals = nil
	keep := map[string]bool{}
	for _, p := range e.Expected {
		if p.At >= offset {
			keep[p.ID] = true
			p.At -= offset
			p.Deadline -= offset
			cut.Expected = append(cut.Expected, p)
		}
	}
	for _, p := range e.Probes {
		if keep[p.ID] {
			p.Sent -= offset
			p.Completed -= offset
			cut.Probes = append(cut.Probes, p)
		}
	}
	for _, v := range e.Intervals[int(offset/e.Step):] {
		v.Start -= offset
		cut.Intervals = append(cut.Intervals, v)
	}
	return cut
}

// ScenarioPolicy makes phase-specific acceptance explicit. A strict throughput
// floor is useful for the historical >200 Mbps gate; ordinary gates are >=.
// RTT uses median/p95 exclusive, maximum inclusive, as in the original plan.
type ScenarioPolicy struct {
	MinMbps          float64
	StrictRate       bool
	Median, P95, Max time.Duration
}

func (p ScenarioPolicy) validate() error {
	if math.IsNaN(p.MinMbps) || math.IsInf(p.MinMbps, 0) || p.MinMbps <= 0 || p.Median <= 0 || p.P95 < p.Median || p.Max < p.P95 {
		return errors.New("invalid scenario policy")
	}
	return nil
}
func GateScenario(s Scenario, e Evidence, p ScenarioPolicy) (EvidenceReport, error) {
	var r EvidenceReport
	if err := p.validate(); err != nil {
		return r, err
	}
	_, r, err := VerifyScenario(s, e)
	if err != nil {
		return r, err
	}
	return r, checkReport(r, p)
}
func checkReport(r EvidenceReport, p ScenarioPolicy) error {
	for _, v := range []float64{r.WorstUpMbps, r.WorstDownMbps} {
		if v < p.MinMbps || (p.StrictRate && v == p.MinMbps) {
			return fmt.Errorf("steady sliding-window goodput %.3f Mbps below required floor", v)
		}
	}
	if r.RTT.Median >= p.Median || r.RTT.P95 >= p.P95 || r.RTT.Max > p.Max {
		return errors.New("steady RTT gate failed")
	}
	return nil
}

// GateRepeats requires exactly the supplied declared trials, distinct seeds,
// identical environments apart from seed, and a single source identity. The
// seed is part of each scenario digest but must not be used to change workload
// or network conditions silently. A failed trial cannot be omitted.
func GateRepeats(scenarios []Scenario, trials []Evidence, p ScenarioPolicy, required int) error {
	if required < 1 || len(scenarios) != required || len(trials) != required {
		return errors.New("incomplete trial cohort")
	}
	seen := map[int64]bool{}
	base := scenarios[0]
	base.Seed = 0
	digest, err := base.SHA256()
	if err != nil {
		return err
	}
	for i, s := range scenarios {
		if seen[s.Seed] || trials[i].SourceSHA != trials[0].SourceSHA {
			return errors.New("repeated seed or source mismatch")
		}
		seen[s.Seed] = true
		norm := s
		norm.Seed = 0
		h, err := norm.SHA256()
		if err != nil || h != digest {
			return errors.New("unmatched repeat scenario")
		}
		if _, err = GateScenario(s, trials[i], p); err != nil {
			return fmt.Errorf("trial %d: %w", i, err)
		}
	}
	return nil
}
