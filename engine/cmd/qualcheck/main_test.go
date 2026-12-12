package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	q "itom.local/engine/qualification"
	"strings"
	"testing"
	"time"
)

func TestCheckRejectsMalformedRequests(t *testing.T) {
	for _, input := range []string{"", `{}`, `{"Version":1,"RequiredRepeats":1}`, `{"Version":1,"RequiredRepeats":3}`, `{"Version":1,"Unknown":true}`, `{"Version":1} {}`, `{"Version":1} invalid`} {
		var b bytes.Buffer
		if code := check(strings.NewReader(input), &b); code != 1 {
			t.Fatalf("input %q: exit %d", input, code)
		}
		var r response
		if err := json.Unmarshal(b.Bytes(), &r); err != nil || r.Passed || r.Error == "" {
			t.Fatal(b.String(), err)
		}
	}
}

func TestCheckCompleteCohort(t *testing.T) {
	r := request{Version: 1, RequiredRepeats: 3, Gate: q.CampaignPolicy{MinMbps: 1, Median: 150 * time.Millisecond, P95: 200 * time.Millisecond, Max: 250 * time.Millisecond, QuietP95: 150 * time.Millisecond}, Comparison: q.ComparisonPolicy{MaxRegression: .05, MinImprovement: .1}}
	for i := 1; i <= 3; i++ {
		c := q.Campaign{Version: 1, Scenario: q.Scenario{Version: 1, Name: "local-verifier", Duration: 2 * time.Second, Step: time.Second, Sliding: time.Second, Seed: int64(i), Accounts: 1, Phases: []q.LinkPhase{{UpBPS: 100_000_000, DownBPS: 100_000_000}}}, ConfiguredAccounts: 1, LiteralMode: "minus", PeerPhases: []q.LinkPhase{{UpBPS: 100_000_000, DownBPS: 100_000_000}}, Workloads: []q.Workload{{Until: 2 * time.Second, Kind: "bulk", Up: q.Offer{Streams: 1, Saturated: true}, Down: q.Offer{Streams: 1, Saturated: true}, UnitBytes: 1024}}}
		for j := 0; j < 2; j++ {
			for target := 0; target <= 1; target++ {
				id := fmt.Sprintf("%d/%d", j, target)
				at := time.Duration(j) * time.Second
				c.Scenario.Probes = append(c.Scenario.Probes, q.ProbeSpec{ID: id, At: at, Deadline: at + 500*time.Millisecond})
				c.Targets = append(c.Targets, q.ProbeTarget{ID: id, Account: target})
			}
		}
		h, err := c.SHA256()
		if err != nil {
			t.Fatal(err)
		}
		mk := func(candidate bool) q.ObservedRun {
			id := "old"
			src := "a"
			artifact := "c"
			delay := 100 * time.Millisecond
			if candidate {
				id = "new"
				src = "b"
				artifact = "d"
				delay = 80 * time.Millisecond
			}
			run := q.ObservedRun{Identity: q.RunIdentity{RunID: fmt.Sprintf("%s-%d", id, i), ArtifactSHA256: strings.Repeat(artifact, 64), RunnerSHA256: strings.Repeat("e", 64), EnvironmentSHA256: strings.Repeat("f", 64)}, Evidence: q.Evidence{SourceSHA: strings.Repeat(src, 40), FixtureSHA: h, Seed: int64(i), Duration: c.Scenario.Duration, Step: c.Scenario.Step, Expected: c.Scenario.Probes}}
			for _, p := range c.Scenario.Probes {
				run.Evidence.Probes = append(run.Evidence.Probes, q.ProbeResult{ID: p.ID, Sent: p.At, Completed: p.At + delay})
			}
			for j := 0; j < 2; j++ {
				at := time.Duration(j) * time.Second
				const n = 1 << 20
				run.Evidence.Intervals = append(run.Evidence.Intervals, q.Interval{Start: at, Up: n, Down: n})
				run.Admission = append(run.Admission, q.AdmissionSample{Start: at, Accounts: []q.AccountUse{{Account: 1, Granted: true, ClientRoles: q.RoleAll, ServerRoles: q.RoleAll, Up: n, Down: n}}})
				dir := q.DirectionDemand{Generated: n, ReadyThroughout: true, Delivered: []q.OriginDelivery{{Phase: 0, Bytes: n}}}
				run.Demand = append(run.Demand, q.DemandSample{Start: at, Up: dir, Down: dir})
			}
			return run
		}
		r.Campaigns = append(r.Campaigns, c)
		r.Baseline = append(r.Baseline, mk(false))
		r.Candidate = append(r.Candidate, mk(true))
	}
	execute := func(want int) response {
		t.Helper()
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if code := check(bytes.NewReader(raw), &buf); code != want {
			t.Fatal(code, buf.String())
		}
		var result response
		if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if v := execute(0); !v.Passed || v.ReportedPairs != 3 || len(v.Results) != 3 {
		t.Fatal(v)
	}
	r.Candidate[2].Demand = nil
	if v := execute(1); v.Passed || v.Error == "" {
		t.Fatal(v)
	}
}

func TestCheckRejectsDuplicateFields(t *testing.T) {
	var out bytes.Buffer
	if check(strings.NewReader(`{"Version":1,"version":1}`), &out) != 1 || !strings.Contains(out.String(), "duplicate JSON field") {
		t.Fatal(out.String())
	}
}
