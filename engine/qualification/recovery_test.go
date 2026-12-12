package qualification

import (
	"testing"
	"time"
)

func recoveryFixture(t *testing.T) (Scenario, Evidence) {
	t.Helper()
	s, e := scenarioFixture(t, 1)
	s.Duration = 8 * time.Second
	s.Phases = []LinkPhase{{At: 0, RawRTT: 20 * time.Millisecond, UpBPS: 500_000_000, DownBPS: 500_000_000}, {At: 2 * time.Second}, {At: 4 * time.Second, RawRTT: 30 * time.Millisecond, UpBPS: 500_000_000, DownBPS: 500_000_000}}
	s.Probes = nil
	e.Expected = nil
	e.Probes = nil
	e.Intervals = nil
	e.Duration = s.Duration
	for i := 0; i < 8; i++ {
		at := time.Duration(i) * time.Second
		spec := ProbeSpec{ID: string(rune('a' + i)), At: at, Deadline: at + 500*time.Millisecond}
		s.Probes = append(s.Probes, spec)
		e.Expected = append(e.Expected, spec)
		p := ProbeResult{ID: spec.ID, Sent: at, Completed: at + 100*time.Millisecond}
		v := Interval{Start: at, Up: 25_000_000, Down: 25_000_000}
		if i == 2 || i == 3 {
			p.TimedOut = true
			p.Completed = spec.Deadline
			v.Up = 0
			v.Down = 0
		}
		e.Probes = append(e.Probes, p)
		e.Intervals = append(e.Intervals, v)
	}
	h, err := s.SHA256()
	if err != nil {
		t.Fatal(err)
	}
	e.FixtureSHA = h
	return s, e
}
func TestRecoverySeparateForcedOutageGate(t *testing.T) {
	s, e := recoveryFixture(t)
	r, err := GateRecovery(s, e, time.Second, policy)
	if err != nil || r.ExpectedTimeouts != 2 || r.FirstSuccess != 100*time.Millisecond || r.Post.WorstUpMbps != 200 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err = GateScenario(s, e, policy); err == nil {
		t.Fatal("healthy gate silently waived outage")
	}
}
func TestRecoveryFailsPostOutageAndMissingEvidence(t *testing.T) {
	cases := map[string]func(*Evidence){"late": func(e *Evidence) { e.Probes[4].TimedOut = true; e.Probes[4].Completed = e.Expected[4].Deadline }, "pre-outage": func(e *Evidence) { e.Probes[1].TimedOut = true; e.Probes[1].Completed = e.Expected[1].Deadline }, "missing": func(e *Evidence) { e.Probes = e.Probes[:7] }, "false timeout timestamp": func(e *Evidence) { e.Probes[2].Completed = e.Expected[2].Deadline - time.Millisecond }, "stalled tail": func(e *Evidence) { e.Intervals[6].Up = 0 }}
	for n, f := range cases {
		t.Run(n, func(t *testing.T) {
			s, e := recoveryFixture(t)
			f(&e)
			if _, err := GateRecovery(s, e, time.Second, policy); err == nil {
				t.Fatal("invalid recovery passed")
			}
		})
	}
}

func TestRecoveryRejectsSuccessInsideTotalOutage(t *testing.T) {
	s, e := recoveryFixture(t)
	// One other timeout still occurs, but this request and reply both fall
	// entirely inside the interval where neither direction is available.
	e.Probes[2].TimedOut = false
	e.Probes[2].Completed = e.Probes[2].Sent + 100*time.Millisecond
	if _, err := GateRecovery(s, e, time.Second, policy); err == nil {
		t.Fatal("impossible recovery evidence accepted")
	}
}

func TestRecoveryChecksActualExchangeAcrossDeadlineBoundary(t *testing.T) {
	s, e := recoveryFixture(t)
	// The deadline permits waiting for the link to return. It does not
	// permit a reply while the request still cannot cross the link.
	s.Probes[3].Deadline = 4500 * time.Millisecond
	e.Expected[3] = s.Probes[3]
	var err error
	e.FixtureSHA, err = s.SHA256()
	if err != nil {
		t.Fatal(err)
	}
	e.Probes[3].TimedOut = false
	e.Probes[3].Completed = 3100 * time.Millisecond
	if _, err := GateRecovery(s, e, time.Second, policy); err == nil {
		t.Fatal("late deadline hid an exchange during the outage")
	}
	e.Probes[3].Completed = 4100 * time.Millisecond
	if _, err := GateRecovery(s, e, time.Second, policy); err != nil {
		t.Fatal(err)
	}
}
