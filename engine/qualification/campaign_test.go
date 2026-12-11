package qualification

import (
	"fmt"
	"testing"
	"time"
)

func campaignFixture(t *testing.T) (Campaign, Evidence) {
	t.Helper()
	s, e := scenarioFixture(t, 1)
	s.Accounts = 2
	s.Duration = 6 * time.Second
	s.Probes = nil
	e.Expected = nil
	e.Probes = nil
	e.Intervals = nil
	e.Duration = s.Duration
	c := Campaign{Version: 1, Scenario: s, ConfiguredAccounts: 3, LiteralMode: "minus", PeerPhases: []LinkPhase{{At: 0, RawRTT: 25 * time.Millisecond, UpBPS: 1_000_000_000, DownBPS: 1_000_000_000}}, Workloads: []Workload{{At: 0, Until: time.Second, Kind: "idle"}, {At: time.Second, Until: 2 * time.Second, Kind: "light", Up: Offer{Streams: 1, OfferedBPS: 2_000_000}, Down: Offer{Streams: 1, OfferedBPS: 2_000_000}, UnitBytes: 1024}, {At: 2 * time.Second, Until: 6 * time.Second, Kind: "bulk", Up: Offer{Streams: 8, Saturated: true}, Down: Offer{Streams: 8, Saturated: true}, UnitBytes: 65536}}}
	for i := 0; i < 6; i++ {
		at := time.Duration(i) * time.Second
		for account := 0; account <= 2; account++ {
			id := fmt.Sprintf("%d/%d", i, account)
			q := ProbeSpec{ID: id, At: at, Deadline: at + 500*time.Millisecond}
			c.Scenario.Probes = append(c.Scenario.Probes, q)
			c.Targets = append(c.Targets, ProbeTarget{id, account})
			e.Expected = append(e.Expected, q)
			e.Probes = append(e.Probes, ProbeResult{ID: id, Sent: at, Completed: at + 100*time.Millisecond})
		}
		n := uint64(25_000_000)
		if i < 2 {
			n = 0
		}
		e.Intervals = append(e.Intervals, Interval{at, n, n})
	}
	h, err := c.SHA256()
	if err != nil {
		t.Fatal(err)
	}
	e.FixtureSHA = h
	return c, e
}

var campaignPolicy = CampaignPolicy{MinMbps: 150, Median: 150 * time.Millisecond, P95: 200 * time.Millisecond, Max: 200 * time.Millisecond, QuietP95: 150 * time.Millisecond, Ramp: time.Second}

func TestCampaignSeparatesIdleLightAndSaturatedPhases(t *testing.T) {
	c, e := campaignFixture(t)
	r, err := GateCampaign(c, e, campaignPolicy)
	if err != nil || len(r.Phases) != 3 || r.Phases[0].UpMbps != 0 || r.Phases[2].WorstUpMbps != 200 || len(r.Phases[2].Accounts) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	e.Intervals[3].Up = 0
	if _, err = GateCampaign(c, e, campaignPolicy); err == nil {
		t.Fatal("bulk stall ignored")
	}
}
func TestCampaignWholePhaseIncludesRamp(t *testing.T) {
	c, e := campaignFixture(t)
	e.Intervals[2].Up = 0
	p := campaignPolicy
	p.MinMbps = 200
	if _, err := GateCampaign(c, e, p); err == nil {
		t.Fatal("ramp omission hid slow whole phase")
	}
}
func TestCampaignRejectsSlowAccountQuietProbe(t *testing.T) {
	c, e := campaignFixture(t)
	e.Probes[1].Completed = 160 * time.Millisecond
	if _, err := GateCampaign(c, e, campaignPolicy); err == nil {
		t.Fatal("account latency hidden by app aggregate")
	}
}
func TestCampaignBindsDemandTopologyAndTargets(t *testing.T) {
	cases := map[string]func(*Campaign){"literal": func(c *Campaign) { c.LiteralMode = "plus" }, "peer": func(c *Campaign) { c.PeerPhases[0].RawRTT++ }, "configured count": func(c *Campaign) { c.ConfiguredAccounts++ }, "workload": func(c *Campaign) { c.Workloads[2].Up.Streams++ }, "target": func(c *Campaign) { c.Targets[0].Account = 2 }}
	for n, f := range cases {
		t.Run(n, func(t *testing.T) {
			c, e := campaignFixture(t)
			f(&c)
			if _, err := GateCampaign(c, e, campaignPolicy); err == nil {
				t.Fatal("mismatched campaign accepted")
			}
		})
	}
}
func TestCampaignRequiresAllPerPhaseTargets(t *testing.T) {
	c, _ := campaignFixture(t)
	c.Targets[0].Account = 1
	if err := c.Validate(); err == nil {
		t.Fatal("missing app target ignored")
	}
	c, _ = campaignFixture(t)
	c.Workloads[1].At += time.Second
	if err := c.Validate(); err == nil {
		t.Fatal("workload gap accepted")
	}
}
