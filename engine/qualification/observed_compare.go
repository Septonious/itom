package qualification

import (
	"errors"
	"fmt"
	"strings"
)

// RunIdentity binds a recorded trial to declared immutable build, runner and
// environment digests. These are provenance claims, not remote attestations.
// A trusted independent collector must compute them from the actual inputs.
type RunIdentity struct {
	RunID             string
	ArtifactSHA256    string
	RunnerSHA256      string
	EnvironmentSHA256 string
}

type ObservedRun struct {
	Identity  RunIdentity
	Evidence  Evidence
	Admission []AdmissionSample
	Demand    []DemandSample
}

type ObservedComparison struct {
	Metrics                               ComparisonResult
	BaselineAdmission, CandidateAdmission AdmissionReport
	BaselineDemand, CandidateDemand       DemandReport
}

func (id RunIdentity) valid() bool {
	if len(id.RunID) == 0 || len(id.RunID) > 128 || strings.TrimSpace(id.RunID) != id.RunID {
		return false
	}
	for _, h := range []string{id.ArtifactSHA256, id.RunnerSHA256, id.EnvironmentSHA256} {
		if !validSHA(h, 32) || strings.Trim(h, "0") == "" {
			return false
		}
	}
	return true
}

func sameEnvironment(a, b RunIdentity) bool {
	return strings.EqualFold(a.RunnerSHA256, b.RunnerSHA256) && strings.EqualFold(a.EnvironmentSHA256, b.EnvironmentSHA256)
}

// CompareObservedCampaign is the strict paired entry point. Missing or
// inconsistent evidence invalidates either run. A complete but underperforming
// baseline is retained; only the candidate must meet the absolute delivery
// and account-availability gates. This is offline comparison, not a runner.
func CompareObservedCampaign(c Campaign, baseline, candidate ObservedRun, gate CampaignPolicy, p ComparisonPolicy) (r ObservedComparison, err error) {
	a, b := baseline.Identity, candidate.Identity
	if strings.Trim(baseline.Evidence.SourceSHA, "0") == "" || strings.Trim(candidate.Evidence.SourceSHA, "0") == "" || !a.valid() || !b.valid() || a.RunID == b.RunID || !sameEnvironment(a, b) || strings.EqualFold(a.ArtifactSHA256, b.ArtifactSHA256) {
		return r, errors.New("invalid or unmatched build/runner/environment identities")
	}
	r.BaselineAdmission, err = InspectFixedGrant(c, baseline.Admission)
	if err != nil {
		return r, fmt.Errorf("baseline admission: %w", err)
	}
	if err = reconcileAdmissionBytes(baseline.Evidence, baseline.Admission); err != nil {
		return r, fmt.Errorf("baseline admission accounting: %w", err)
	}
	r.BaselineDemand, err = InspectDemand(c, baseline.Evidence, baseline.Demand)
	if err != nil {
		return r, fmt.Errorf("baseline demand: %w", err)
	}
	r.CandidateAdmission, err = InspectFixedGrant(c, candidate.Admission)
	if err != nil {
		return r, fmt.Errorf("candidate admission: %w", err)
	}
	if err = reconcileAdmissionBytes(candidate.Evidence, candidate.Admission); err != nil {
		return r, fmt.Errorf("candidate admission accounting: %w", err)
	}
	if r.CandidateAdmission.MissingRoleSamples != 0 || r.CandidateAdmission.UnusedAccountDirections != 0 {
		return r, errors.New("candidate account availability gate")
	}
	r.CandidateDemand, err = GateDemand(c, candidate.Evidence, candidate.Demand)
	if err != nil {
		return r, fmt.Errorf("candidate demand: %w", err)
	}
	r.Metrics, err = CompareCampaign(c, baseline.Evidence, candidate.Evidence, gate, p)
	return r, err
}

// CompareObservedRepeats accepts exactly the declared cohort. A run identifier
// cannot be reused even on the opposite side of another pair. Only seed may
// vary in the campaign; both build artifacts and the runner/environment remain
// fixed. A failed repeat cannot disappear into an aggregate average.
func CompareObservedRepeats(cs []Campaign, old, new []ObservedRun, gate CampaignPolicy, p ComparisonPolicy, required int) ([]ObservedComparison, error) {
	if required < 1 || len(cs) != required || len(old) != required || len(new) != required {
		return nil, errors.New("incomplete observed cohort")
	}
	base := cs[0]
	base.Scenario.Seed = 0
	digest, err := base.SHA256()
	if err != nil {
		return nil, err
	}
	seenSeeds := map[int64]bool{}
	seenRuns := map[string]bool{}
	out := make([]ObservedComparison, 0, required)
	for i, c := range cs {
		a, b := old[i], new[i]
		if seenSeeds[c.Scenario.Seed] || seenRuns[a.Identity.RunID] || seenRuns[b.Identity.RunID] || a.Identity.RunID == b.Identity.RunID {
			return out, errors.New("duplicate seed or run identity")
		}
		if !strings.EqualFold(a.Evidence.SourceSHA, old[0].Evidence.SourceSHA) || !strings.EqualFold(b.Evidence.SourceSHA, new[0].Evidence.SourceSHA) || !strings.EqualFold(a.Identity.ArtifactSHA256, old[0].Identity.ArtifactSHA256) || !strings.EqualFold(b.Identity.ArtifactSHA256, new[0].Identity.ArtifactSHA256) || !sameEnvironment(a.Identity, old[0].Identity) || !sameEnvironment(b.Identity, new[0].Identity) {
			return out, errors.New("cohort build or environment changed")
		}
		norm := c
		norm.Scenario.Seed = 0
		h, err := norm.SHA256()
		if err != nil || h != digest {
			return out, errors.New("campaign changed across observed repeats")
		}
		seenSeeds[c.Scenario.Seed] = true
		seenRuns[a.Identity.RunID] = true
		seenRuns[b.Identity.RunID] = true
		r, err := CompareObservedCampaign(c, a, b, gate, p)
		out = append(out, r)
		if err != nil {
			return out, fmt.Errorf("pair %d: %w", i, err)
		}
	}
	return out, nil
}
