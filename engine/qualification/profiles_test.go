package qualification

import (
	"testing"
	"time"
)

func TestHomeManifestMatrixAndIdentity(t *testing.T) {
	seen := map[string]bool{}
	for _, mode := range []string{"minus", "plus"} {
		for _, duration := range []time.Duration{15 * time.Second, 60 * time.Second} {
			for seed := int64(1); seed <= 3; seed++ {
				c, e := HomeCampaign(mode, seed, duration, 0)
				if e != nil {
					t.Fatal(e)
				}
				h, e := c.SHA256()
				if e != nil || seen[h] {
					t.Fatal(h, e)
				}
				seen[h] = true
				bulk := 0
				for _, w := range c.Workloads {
					if w.Kind == "bulk" {
						bulk++
						if w.Until-w.At != duration {
							t.Fatal(w)
						}
					}
				}
				if bulk != 3 || c.Scenario.Accounts != 8 || c.ConfiguredAccounts != 15 {
					t.Fatal("wrong manifest")
				}
				same, e := HomeCampaign(mode, seed, duration, 0)
				if e != nil {
					t.Fatal(e)
				}
				h2, _ := same.SHA256()
				if h != h2 {
					t.Fatal("nondeterministic manifest")
				}
			}
		}
	}
	if len(seen) != 12 {
		t.Fatal(len(seen))
	}
	c, e := HomeCampaign("minus", 1, 15*time.Second, 70*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	h, _ := c.SHA256()
	if seen[h] {
		t.Fatal("provider delay omitted from digest")
	}
}
func TestCellularManifestContainsRateDipAndRecovery(t *testing.T) {
	c, e := VariableCellularCampaign("minus", 1)
	if e != nil {
		t.Fatal(e)
	}
	p := c.Scenario.Phases
	if p[2].UpBPS != 1_000_000 || p[2].RawRTT != 200*time.Millisecond || p[len(p)-1].DownBPS <= p[2].DownBPS {
		t.Fatal(p)
	}
	if c.Scenario.Accounts != 4 || c.Scenario.Duration != 60*time.Second {
		t.Fatal(c.Scenario)
	}
}
