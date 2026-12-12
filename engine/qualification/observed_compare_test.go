package qualification

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func observedFixture(t *testing.T, seed int64) (Campaign, ObservedRun, ObservedRun) {
	t.Helper()
	c, e, d := demandFixture(t)
	c.Scenario.Seed = seed
	e.Seed = seed
	e.FixtureSHA, _ = c.SHA256()
	a := ObservedRun{Identity: RunIdentity{fmt.Sprintf("old-%d", seed), strings.Repeat("a", 64), strings.Repeat("c", 64), strings.Repeat("d", 64)}, Evidence: e, Admission: admissionFixture(c, e), Demand: d}
	_, fresh, dd := demandFixture(t)
	fresh.Seed = seed
	fresh.FixtureSHA = e.FixtureSHA
	fresh.SourceSHA = strings.Repeat("3", 40)
	for i := range fresh.Probes {
		fresh.Probes[i].Completed -= 20 * time.Millisecond
	}
	b := ObservedRun{Identity: RunIdentity{fmt.Sprintf("new-%d", seed), strings.Repeat("b", 64), strings.Repeat("c", 64), strings.Repeat("d", 64)}, Evidence: fresh, Admission: admissionFixture(c, fresh), Demand: dd}
	return c, a, b
}
func TestObservedComparisonComplete(t *testing.T) {
	c, a, b := observedFixture(t, 1)
	r, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison)
	if err != nil || r.Metrics.Improved == 0 {
		t.Fatal(r, err)
	}
}
func TestObservedComparisonRejectsMetricOnly(t *testing.T) {
	for _, which := range []string{"baseline demand", "candidate demand", "baseline admission", "candidate admission"} {
		t.Run(which, func(t *testing.T) {
			c, a, b := observedFixture(t, 1)
			switch which {
			case "baseline demand":
				a.Demand = nil
			case "candidate demand":
				b.Demand = nil
			case "baseline admission":
				a.Admission = nil
			case "candidate admission":
				b.Admission = nil
			}
			if _, err := CompareCampaign(c, a.Evidence, b.Evidence, campaignPolicy, comparison); err != nil {
				t.Fatal("old metric gate should pass", err)
			}
			if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil {
				t.Fatal("missing evidence accepted")
			}
		})
	}
}
func TestObservedComparisonRetainsBaselineDefects(t *testing.T) {
	c, a, b := observedFixture(t, 1)
	a.Admission[2].Accounts[0].ClientRoles = RoleControlReader
	for i := 2; i < len(a.Admission); i++ {
		a.Admission[i].Accounts[1].Up += a.Admission[i].Accounts[0].Up
		a.Admission[i].Accounts[0].Up = 0
	}
	a.Demand[2].Up.Generated += c.Workloads[2].UnitBytes
	r, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison)
	if err != nil || r.BaselineAdmission.MissingRoleSamples != 1 || r.BaselineAdmission.UnusedAccountDirections != 1 || r.BaselineDemand.Up[2].Generated <= r.BaselineDemand.Up[2].Delivered {
		t.Fatal(r, err)
	}
}
func TestObservedComparisonRejectsCandidateDefects(t *testing.T) {
	c, a, b := observedFixture(t, 1)
	b.Admission[2].Accounts[0].ClientRoles = RoleControlReader
	if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil {
		t.Fatal("missing role accepted")
	}
	c, a, b = observedFixture(t, 1)
	b.Demand[2].Up.Generated += c.Workloads[2].UnitBytes
	if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil {
		t.Fatal("undrained candidate passed")
	}
}
func TestObservedComparisonRejectsProvenanceMismatch(t *testing.T) {
	for _, which := range []string{"artifact", "runner", "environment", "empty", "zero", "run"} {
		t.Run(which, func(t *testing.T) {
			c, a, b := observedFixture(t, 1)
			switch which {
			case "artifact":
				b.Identity.ArtifactSHA256 = strings.ToUpper(a.Identity.ArtifactSHA256)
			case "runner":
				b.Identity.RunnerSHA256 = strings.Repeat("e", 64)
			case "environment":
				b.Identity.EnvironmentSHA256 = strings.Repeat("e", 64)
			case "empty":
				b.Identity.RunID = ""
			case "zero":
				b.Identity.ArtifactSHA256 = strings.Repeat("0", 64)
			case "run":
				b.Identity.RunID = a.Identity.RunID
			}
			if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil {
				t.Fatal("invalid identity passed")
			}
		})
	}
}
func observedCohort(t *testing.T) ([]Campaign, []ObservedRun, []ObservedRun) {
	t.Helper()
	var cs []Campaign
	var aa, bb []ObservedRun
	for i := 1; i <= 3; i++ {
		c, a, b := observedFixture(t, int64(i))
		cs = append(cs, c)
		aa = append(aa, a)
		bb = append(bb, b)
	}
	return cs, aa, bb
}
func TestObservedRepeatsAllPairs(t *testing.T) {
	cs, a, b := observedCohort(t)
	r, err := CompareObservedRepeats(cs, a, b, campaignPolicy, comparison, 3)
	if err != nil || len(r) != 3 {
		t.Fatal(r, err)
	}
	b[2].Evidence.Probes = append([]ProbeResult(nil), a[2].Evidence.Probes...)
	if _, err := CompareObservedRepeats(cs, a, b, campaignPolicy, comparison, 3); err == nil {
		t.Fatal("no improvement pair averaged away")
	}
}
func TestObservedRepeatsRejectsChanges(t *testing.T) {
	for _, which := range []string{"missing", "seed", "run", "artifact", "runner", "source", "campaign"} {
		t.Run(which, func(t *testing.T) {
			cs, a, b := observedCohort(t)
			switch which {
			case "missing":
				b = b[:2]
			case "seed":
				cs[2].Scenario.Seed = cs[0].Scenario.Seed
			case "run":
				b[2].Identity.RunID = a[0].Identity.RunID
			case "artifact":
				b[2].Identity.ArtifactSHA256 = strings.Repeat("e", 64)
			case "runner":
				a[2].Identity.RunnerSHA256 = strings.Repeat("e", 64)
				b[2].Identity.RunnerSHA256 = a[2].Identity.RunnerSHA256
			case "source":
				b[2].Evidence.SourceSHA = strings.Repeat("e", 40)
			case "campaign":
				cs[2].LiteralMode = "plus"
			}
			if _, err := CompareObservedRepeats(cs, a, b, campaignPolicy, comparison, 3); err == nil {
				t.Fatal("invalid cohort passed")
			}
		})
	}
}
func TestBaselineAdmissionMalformedStillRejected(t *testing.T) {
	c, a, b := observedFixture(t, 1)
	a.Admission[2].Accounts[0].ClientRoles = RoleControlReader
	a.Admission[3].Accounts[1].Account = 1
	if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil {
		t.Fatal("malformed baseline accepted")
	}
}

func TestObservedComparisonRejectsContradictoryAccountTotals(t *testing.T) {
	for _, side := range []string{"baseline", "candidate"} {
		for _, kind := range []string{"under", "over", "overflow", "shift"} {
			t.Run(side+"/"+kind, func(t *testing.T) {
				c, a, b := observedFixture(t, 1)
				run := &a
				if side == "candidate" {
					run = &b
				}
				s := run.Admission
				switch kind {
				case "under":
					s[2].Accounts[0].Up--
				case "over":
					s[2].Accounts[0].Down++
				case "overflow":
					s[2].Accounts[0].Up = ^uint64(0)
				case "shift":
					s[2].Accounts[0].Up--
					s[3].Accounts[0].Up++
				}
				if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil || !strings.Contains(err.Error(), side+" admission accounting") {
					t.Fatalf("contradiction not rejected at the expected boundary: %v", err)
				}
			})
		}
	}
}

func TestObservedComparisonRejectsInvalidRunLabels(t *testing.T) {
	for _, label := range []string{"control\nlabel", "nul\x00label", string([]byte{0xff})} {
		c, a, b := observedFixture(t, 1)
		b.Identity.RunID = label
		if _, err := CompareObservedCampaign(c, a, b, campaignPolicy, comparison); err == nil {
			t.Fatalf("invalid run identity accepted: %q", label)
		}
	}
}
