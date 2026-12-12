package qualification

import (
	"testing"
	"time"
)

func scenarioFixture(t *testing.T, seed int64) (Scenario, Evidence) {
	t.Helper()
	e := evidenceFixture()
	s := Scenario{Version: 1, Name: "home-qualification-example", Duration: e.Duration, Step: e.Step, Warmup: time.Second, Sliding: time.Second, Seed: seed, Accounts: 8, Phases: []LinkPhase{{At: 0, RawRTT: 6 * time.Millisecond, StoreDelay: 70 * time.Millisecond, UpBPS: 500_000_000, DownBPS: 500_000_000}}, Probes: e.Expected}
	h, err := s.SHA256()
	if err != nil {
		t.Fatal(err)
	}
	e.FixtureSHA = h
	e.Seed = seed
	return s, e
}

var policy = ScenarioPolicy{MinMbps: 150, Median: 150 * time.Millisecond, P95: 200 * time.Millisecond, Max: 200 * time.Millisecond}

func TestScenarioDigestBindsConditions(t *testing.T) {
	s, e := scenarioFixture(t, 1)
	s.Phases[0].StoreDelay++
	if _, _, err := VerifyScenario(s, e); err == nil {
		t.Fatal("provider change not detected")
	}
	s, e = scenarioFixture(t, 1)
	s.Probes[0].Deadline++
	if _, _, err := VerifyScenario(s, e); err == nil {
		t.Fatal("schedule change not detected")
	}
	s, e = scenarioFixture(t, 1)
	s.Accounts++
	if _, _, err := VerifyScenario(s, e); err == nil {
		t.Fatal("account change not detected")
	}
}
func TestScenarioWarmupCannotHideMissingObservations(t *testing.T) {
	s, e := scenarioFixture(t, 1)
	e.Intervals[0].Up = 0
	e.Intervals[0].Down = 0
	full, steady, err := VerifyScenario(s, e)
	if err != nil || full.UpMbps != 150 || steady.UpMbps != 200 || steady.WorstUpMbps != 200 {
		t.Fatalf("full=%+v steady=%+v err=%v", full, steady, err)
	}
	if _, err = GateScenario(s, e, policy); err != nil {
		t.Fatal(err)
	}
	e.Probes[0].TimedOut = true
	if _, err = GateScenario(s, e, policy); err == nil {
		t.Fatal("missing warmup observation ignored")
	}
}
func TestScenarioStrictAndWorstWindow(t *testing.T) {
	s, e := scenarioFixture(t, 1)
	p := policy
	p.MinMbps = 200
	p.StrictRate = true
	if _, err := GateScenario(s, e, p); err == nil {
		t.Fatal("strict >200 gate accepted equality")
	}
	p.StrictRate = false
	if _, err := GateScenario(s, e, p); err != nil {
		t.Fatal(err)
	}
	e.Intervals[2].Up = 0
	if _, err := GateScenario(s, e, policy); err == nil {
		t.Fatal("steady stall hidden by average")
	}
}
func TestScenarioRepeatsFailClosed(t *testing.T) {
	var ss []Scenario
	var ee []Evidence
	for i := 0; i < 3; i++ {
		s, e := scenarioFixture(t, int64(i+1))
		ss = append(ss, s)
		ee = append(ee, e)
	}
	if err := GateRepeats(ss, ee, policy, 3); err != nil {
		t.Fatal(err)
	}
	if err := GateRepeats(ss[:2], ee[:2], policy, 3); err == nil {
		t.Fatal("missing trial ignored")
	}
	ee[2].Intervals[3].Down = 0
	if err := GateRepeats(ss, ee, policy, 3); err == nil {
		t.Fatal("failed repeat ignored")
	}
	ss[2], ee[2] = scenarioFixture(t, 1)
	if err := GateRepeats(ss, ee, policy, 3); err == nil {
		t.Fatal("duplicate seed ignored")
	}
}
func TestScenarioRejectsInvalidPhases(t *testing.T) {
	cases := map[string]func(*Scenario){"empty": func(s *Scenario) { s.Phases = nil }, "first": func(s *Scenario) { s.Phases[0].At = time.Second }, "loss": func(s *Scenario) { s.Phases[0].LossPPM = 1000001 }, "negative": func(s *Scenario) { s.Phases[0].RawRTT = -1 }, "duplicate": func(s *Scenario) { s.Phases = append(s.Phases, s.Phases[0]) }, "warmup": func(s *Scenario) { s.Warmup = s.Duration }, "no steady probes": func(s *Scenario) { s.Probes = s.Probes[:1] }, "bad account": func(s *Scenario) { s.Accounts = 21 }}
	for n, f := range cases {
		t.Run(n, func(t *testing.T) {
			s, _ := scenarioFixture(t, 1)
			f(&s)
			if _, err := s.SHA256(); err == nil {
				t.Fatal("invalid scenario accepted")
			}
		})
	}
}

func TestScenarioRejectsNonRoundTrippableIdentifiers(t *testing.T) {
	for _, label := range []string{" leading", "trailing ", "control\nname", string([]byte{0xff})} {
		s, _ := scenarioFixture(t, 1)
		s.Name = label
		if _, err := s.SHA256(); err == nil {
			t.Fatalf("invalid scenario name accepted: %q", label)
		}
		s, _ = scenarioFixture(t, 1)
		s.Probes[0].ID = label
		if _, err := s.SHA256(); err == nil {
			t.Fatalf("invalid probe identity accepted: %q", label)
		}
	}
}
