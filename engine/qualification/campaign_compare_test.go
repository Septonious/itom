package qualification

import (
	"strings"
	"testing"
	"time"
)

var comparison = ComparisonPolicy{MaxRegression: .05, MinImprovement: .10}

func betterCampaign(t *testing.T, seed int64) (Campaign, Evidence, Evidence) {
	t.Helper()
	c, a := campaignFixture(t)
	c.Scenario.Seed = seed
	a.Seed = seed
	h, e := c.SHA256()
	if e != nil {
		t.Fatal(e)
	}
	a.FixtureSHA = h
	b := a
	b.SourceSHA = strings.Repeat("3", 40)
	b.Probes = append([]ProbeResult(nil), a.Probes...)
	b.Intervals = append([]Interval(nil), a.Intervals...)
	for i := range b.Probes {
		b.Probes[i].Completed -= 20 * time.Millisecond
	}
	return c, a, b
}
func TestCampaignComparisonMatchedImprovement(t *testing.T) {
	c, a, b := betterCampaign(t, 1)
	r, e := CompareCampaign(c, a, b, campaignPolicy, comparison)
	if e != nil || r.Improved == 0 || r.Checked == 0 {
		t.Fatal(r, e)
	}
	b.Probes = append([]ProbeResult(nil), a.Probes...)
	if _, e = CompareCampaign(c, a, b, campaignPolicy, comparison); e == nil {
		t.Fatal("identical metrics accepted")
	}
}
func TestCampaignComparisonCannotHideAccountRegression(t *testing.T) {
	c, a, b := betterCampaign(t, 1)
	b.Probes[1].Completed = 110 * time.Millisecond
	if _, e := CompareCampaign(c, a, b, campaignPolicy, comparison); e == nil {
		t.Fatal("account regression hidden by aggregate gain")
	}
}
func TestCampaignComparisonZeroBaselineRetained(t *testing.T) {
	c, a, b := betterCampaign(t, 1)
	for i := 2; i < len(a.Intervals); i++ {
		a.Intervals[i].Up = 0
	}
	r, e := CompareCampaign(c, a, b, campaignPolicy, comparison)
	if e != nil || r.RecoveredZero != 2 {
		t.Fatal(r, e)
	}
	a.Probes = a.Probes[:len(a.Probes)-1]
	if _, e = CompareCampaign(c, a, b, campaignPolicy, comparison); e == nil {
		t.Fatal("incomplete baseline passed")
	}
}
func TestCampaignComparisonEveryPair(t *testing.T) {
	var cs []Campaign
	var aa, bb []Evidence
	for i := 1; i <= 3; i++ {
		c, a, b := betterCampaign(t, int64(i))
		cs = append(cs, c)
		aa = append(aa, a)
		bb = append(bb, b)
	}
	r, e := CompareCampaignRepeats(cs, aa, bb, campaignPolicy, comparison, 3)
	if e != nil || len(r) != 3 {
		t.Fatal(r, e)
	}
	bb[2].Probes = append([]ProbeResult(nil), aa[2].Probes...)
	if _, e = CompareCampaignRepeats(cs, aa, bb, campaignPolicy, comparison, 3); e == nil {
		t.Fatal("failed repeat averaged away")
	}
	if _, e = CompareCampaignRepeats(cs[:2], aa[:2], bb[:2], campaignPolicy, comparison, 3); e == nil {
		t.Fatal("missing repeat ignored")
	}
}

func TestComparisonRequiresDistinctCommitIDs(t *testing.T) {
	c, a, b := betterCampaign(t, 1)
	a.SourceSHA = strings.Repeat("ab", 20)
	b.SourceSHA = strings.ToUpper(a.SourceSHA)
	if _, err := CompareCampaign(c, a, b, campaignPolicy, comparison); err == nil {
		t.Fatal("same commit compared to itself")
	}
	x, y := evidenceFixture(), evidenceFixture()
	x.SourceSHA, y.SourceSHA = a.SourceSHA, b.SourceSHA
	for i := range y.Probes {
		y.Probes[i].Completed -= 20 * time.Millisecond
	}
	if _, _, err := CompareEvidence(x, y, time.Second, comparison); err == nil {
		t.Fatal("same commit accepted as independent evidence")
	}
}
