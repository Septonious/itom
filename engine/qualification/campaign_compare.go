package qualification

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// ComparisonResult separates ratio-based improvements from recovering a
// zero-goodput baseline. A zero is not omitted or used as a ratio divisor.
type ComparisonResult struct {
	Baseline, Candidate              CampaignReport
	Improved, RecoveredZero, Checked int
}

func validComparison(p ComparisonPolicy) bool {
	return !math.IsNaN(p.MaxRegression) && !math.IsNaN(p.MinImprovement) && p.MaxRegression >= 0 && p.MaxRegression < 1 && p.MinImprovement > 0 && p.MinImprovement < 1
}

// CompareCampaign requires candidate absolute acceptance plus matched complete
// evidence. Historical acceptance may fail; incomplete historical evidence
// may not. Only saturated directions have rate comparison, and app and each
// account keep separate latency distributions in every phase.
func CompareCampaign(c Campaign, baseline, candidate Evidence, gate CampaignPolicy, p ComparisonPolicy) (r ComparisonResult, err error) {
	if !validComparison(p) || strings.EqualFold(baseline.SourceSHA, candidate.SourceSHA) {
		return r, errors.New("invalid comparison policy or source identities")
	}
	r.Baseline, err = InspectCampaign(c, baseline, gate.Ramp)
	if err != nil {
		return r, fmt.Errorf("baseline: %w", err)
	}
	r.Candidate, err = GateCampaign(c, candidate, gate)
	if err != nil {
		return r, fmt.Errorf("candidate: %w", err)
	}
	compareRate := func(label string, a, b float64) error {
		r.Checked++
		if a == 0 {
			if b > 0 {
				r.RecoveredZero++
			}
			return nil
		}
		if b < a*(1-p.MaxRegression) {
			return fmt.Errorf("%s goodput regression", label)
		}
		if b >= a*(1+p.MinImprovement) {
			r.Improved++
		}
		return nil
	}
	compareDelay := func(label string, a, b time.Duration) error {
		r.Checked++
		if float64(b) > float64(a)*(1+p.MaxRegression) {
			return fmt.Errorf("%s RTT regression", label)
		}
		if float64(b) <= float64(a)*(1-p.MinImprovement) {
			r.Improved++
		}
		return nil
	}
	for i, a := range r.Baseline.Phases {
		b := r.Candidate.Phases[i]
		if a.Workload.Up.Saturated {
			if err = compareRate(fmt.Sprintf("phase %d upload", i), a.UpMbps, b.UpMbps); err != nil {
				return r, err
			}
			if err = compareRate(fmt.Sprintf("phase %d upload window", i), a.WorstUpMbps, b.WorstUpMbps); err != nil {
				return r, err
			}
		}
		if a.Workload.Down.Saturated {
			if err = compareRate(fmt.Sprintf("phase %d download", i), a.DownMbps, b.DownMbps); err != nil {
				return r, err
			}
			if err = compareRate(fmt.Sprintf("phase %d download window", i), a.WorstDownMbps, b.WorstDownMbps); err != nil {
				return r, err
			}
		}
		aa := append([]Distribution{a.App}, a.Accounts...)
		bb := append([]Distribution{b.App}, b.Accounts...)
		for j, x := range aa {
			y := bb[j]
			label := fmt.Sprintf("phase %d target %d", i, j)
			for k, v := range []time.Duration{x.Median, x.P95, x.Max} {
				if err = compareDelay(label, v, []time.Duration{y.Median, y.P95, y.Max}[k]); err != nil {
					return r, err
				}
			}
		}
	}
	if r.Improved == 0 && r.RecoveredZero == 0 {
		return r, errors.New("no meaningful improvement")
	}
	return r, nil
}

// CompareCampaignRepeats requires the complete declared matched cohort and a
// meaningful gain in every pair. The scenario seed is the only permitted
// manifest change across repetitions. No failed repeat may be averaged away.
func CompareCampaignRepeats(campaigns []Campaign, old, new []Evidence, gate CampaignPolicy, p ComparisonPolicy, required int) ([]ComparisonResult, error) {
	if required < 1 || len(campaigns) != required || len(old) != required || len(new) != required {
		return nil, errors.New("incomplete comparative cohort")
	}
	base := campaigns[0]
	base.Scenario.Seed = 0
	digest, err := base.SHA256()
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	out := make([]ComparisonResult, 0, required)
	for i, c := range campaigns {
		if seen[c.Scenario.Seed] || old[i].SourceSHA != old[0].SourceSHA || new[i].SourceSHA != new[0].SourceSHA {
			return out, errors.New("duplicate seed or source mismatch")
		}
		seen[c.Scenario.Seed] = true
		norm := c
		norm.Scenario.Seed = 0
		h, err := norm.SHA256()
		if err != nil || h != digest {
			return out, errors.New("campaign changed across repeats")
		}
		r, err := CompareCampaign(c, old[i], new[i], gate, p)
		out = append(out, r)
		if err != nil {
			return out, fmt.Errorf("pair %d: %w", i, err)
		}
	}
	return out, nil
}
