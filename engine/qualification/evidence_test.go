package qualification

import (
	"math"
	"strings"
	"testing"
	"time"
)

func evidenceFixture() Evidence {
	e := Evidence{SourceSHA: strings.Repeat("1", 40), FixtureSHA: strings.Repeat("2", 64), Seed: 1, Duration: 4 * time.Second, Step: time.Second}
	for i := 0; i < 4; i++ {
		at := time.Duration(i) * time.Second
		id := string(rune('a' + i))
		e.Expected = append(e.Expected, ProbeSpec{id, at, at + 500*time.Millisecond})
		e.Probes = append(e.Probes, ProbeResult{id, at, at + 100*time.Millisecond, false})
		e.Intervals = append(e.Intervals, Interval{at, 25_000_000, 25_000_000})
	}
	return e
}
func TestEvidenceGridAndWorstWindow(t *testing.T) {
	e := evidenceFixture()
	e.Intervals[1].Up = 0
	r, err := InspectEvidence(e, 2*time.Second)
	if err != nil || r.UpMbps != 150 || r.WorstUpMbps != 100 || r.DownMbps != 200 || r.WorstDownMbps != 200 || r.RTT.Median != 100*time.Millisecond {
		t.Fatalf("%+v %v", r, err)
	}
}
func TestEvidenceRejectsMissingAndDuplicatedObservations(t *testing.T) {
	cases := map[string]func(*Evidence){
		"probe duplicate": func(e *Evidence) { e.Probes[1] = e.Probes[0] }, "schedule duplicate": func(e *Evidence) { e.Expected[1] = e.Expected[0] }, "timeout": func(e *Evidence) { e.Probes[0].TimedOut = true }, "late": func(e *Evidence) { e.Probes[0].Completed = 600 * time.Millisecond }, "before schedule": func(e *Evidence) { e.Probes[1].Sent = 0 }, "missing interval": func(e *Evidence) { e.Intervals = e.Intervals[:3] }, "duplicate interval": func(e *Evidence) { e.Intervals[1] = e.Intervals[0] }, "invalid digest": func(e *Evidence) { e.SourceSHA = "RC41" }, "integrity": func(e *Evidence) { e.IntegrityErrors = 1 }, "overflow": func(e *Evidence) { e.Intervals[0].Up = math.MaxUint64 }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e := evidenceFixture()
			change(&e)
			if _, err := InspectEvidence(e, 2*time.Second); err == nil {
				t.Fatal("bad evidence passed")
			}
		})
	}
}
func TestEvidenceIncludesLocalDispatchDelay(t *testing.T) {
	e := evidenceFixture()
	e.Probes[0].Sent = 50 * time.Millisecond
	e.Probes[0].Completed = 150 * time.Millisecond
	r, err := InspectEvidence(e, time.Second)
	if err != nil || r.RTT.Max != 150*time.Millisecond {
		t.Fatalf("%+v %v", r, err)
	}
}
func TestCompareEvidenceNoRegressionAndMeaningfulImprovement(t *testing.T) {
	a, b := evidenceFixture(), evidenceFixture()
	b.SourceSHA = strings.Repeat("3", 40)
	p := ComparisonPolicy{.05, .10}
	if _, _, err := CompareEvidence(a, b, time.Second, p); err == nil {
		t.Fatal("identical metrics promoted")
	}
	for i := range b.Probes {
		b.Probes[i].Completed -= 20 * time.Millisecond
	}
	if _, _, err := CompareEvidence(a, b, time.Second, p); err != nil {
		t.Fatal(err)
	}
	b.Intervals[1].Up = 10_000_000
	if _, _, err := CompareEvidence(a, b, time.Second, p); err == nil {
		t.Fatal("regression hidden by latency")
	}
	b.Intervals[1].Up = 25_000_000
	b.Seed = 2
	if _, _, err := CompareEvidence(a, b, time.Second, p); err == nil {
		t.Fatal("different seed accepted")
	}
}

func TestEvidenceRejectsPlaceholderDigests(t *testing.T) {
	for _, change := range []func(*Evidence){
		func(e *Evidence) { e.SourceSHA = strings.Repeat("0", 40) },
		func(e *Evidence) { e.FixtureSHA = strings.Repeat("0", 64) },
	} {
		e := evidenceFixture()
		change(&e)
		if _, err := InspectEvidence(e, time.Second); err == nil {
			t.Fatal("placeholder digest accepted")
		}
	}
}

func TestEvidenceRejectsInvalidLabels(t *testing.T) {
	for _, label := range []string{" bad", "bad ", "bad\nlabel", "bad\x00label", string([]byte{0xff}), strings.Repeat("x", 129)} {
		e := evidenceFixture()
		e.Expected[0].ID, e.Probes[0].ID = label, label
		if _, err := InspectEvidence(e, time.Second); err == nil {
			t.Fatalf("invalid label accepted: %q", label)
		}
	}
}

func TestEvidenceRejectsOversizeGrid(t *testing.T) {
	e := evidenceFixture()
	e.Duration = 25 * time.Hour
	e.Step = e.Duration
	e.Intervals = e.Intervals[:1]
	if _, err := InspectEvidence(e, e.Step); err == nil {
		t.Fatal("excess duration accepted")
	}
	e = evidenceFixture()
	e.Step = time.Millisecond
	e.Duration = 100001 * e.Step
	e.Intervals = make([]Interval, 100001)
	for i := range e.Intervals {
		e.Intervals[i].Start = time.Duration(i) * e.Step
	}
	if _, err := InspectEvidence(e, e.Step); err == nil {
		t.Fatal("excess interval count accepted")
	}
}
