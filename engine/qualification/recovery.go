package qualification

import (
	"errors"
	"time"
)

// RecoveryReport records a deliberately interrupted fixture separately from
// ordinary healthy performance. Timeout allowances are restricted to probe
// schedules whose entire request deadline falls inside the declared outage.
type RecoveryReport struct {
	From, Until, FirstSuccess time.Duration
	ExpectedTimeouts          int
	Post                      EvidenceReport
}

// GateRecovery checks a scenario containing exactly one total link outage.
// A probe must succeed within the predeclared recovery budget after service
// returns. The steady tail is gated separately after that deadline. No missed
// probe outside the declared outage is waived.
func GateRecovery(s Scenario, e Evidence, maxRecovery time.Duration, p ScenarioPolicy) (r RecoveryReport, err error) {
	if err = matchScenario(s, e); err != nil {
		return r, err
	}
	if err = p.validate(); err != nil {
		return r, err
	}
	if maxRecovery <= 0 || maxRecovery%s.Step != 0 {
		return r, errors.New("invalid recovery budget")
	}
	found, restored := false, false
	for _, phase := range s.Phases {
		down := phase.UpBPS == 0 && phase.DownBPS == 0
		if down {
			if restored {
				return r, errors.New("multiple outage windows")
			}
			if !found {
				r.From = phase.At
				found = true
			}
		}
		if !down && found && !restored {
			if phase.UpBPS == 0 || phase.DownBPS == 0 {
				return r, errors.New("partial restoration unsupported")
			}
			r.Until = phase.At
			restored = true
		}
	}
	if !found || !restored || r.From == 0 || maxRecovery > s.Duration-r.Until || r.Until+maxRecovery > s.Duration-s.Sliding {
		return r, errors.New("incomplete outage/recovery window")
	}
	allow := func(q ProbeSpec) bool { return q.At >= r.From && q.Deadline <= r.Until }
	full, err := inspectEvidence(e, s.Sliding, allow)
	if err != nil {
		return r, err
	}
	r.ExpectedTimeouts = full.ExpectedTimeouts
	var before, scheduledAfter bool
	at := map[string]time.Duration{}
	for _, q := range s.Probes {
		at[q.ID] = q.At
		if q.Deadline <= r.From {
			before = true
		}
		if q.At >= r.Until && q.Deadline <= r.Until+maxRecovery {
			scheduledAfter = true
		}
	}
	if !before || !scheduledAfter || r.ExpectedTimeouts == 0 {
		return r, errors.New("missing pre-outage, outage or recovery evidence")
	}
	var first time.Duration
	for _, v := range e.Probes {
		// Deadlines govern timeout allowances. A later deadline cannot
		// explain a successful exchange while both directions are down.
		if !v.TimedOut && v.Sent >= r.From && v.Completed <= r.Until {
			return r, errors.New("successful probe entirely within total outage")
		}
		if !v.TimedOut && at[v.ID] >= r.Until && v.Completed <= r.Until+maxRecovery && (first == 0 || v.Completed < first) {
			first = v.Completed
		}
	}
	if first == 0 {
		return r, errors.New("no successful recovery probe before deadline")
	}
	r.FirstSuccess = first - r.Until
	r.Post, err = InspectEvidence(cutEvidence(e, r.Until+maxRecovery), s.Sliding)
	if err != nil {
		return r, err
	}
	return r, checkReport(r.Post, p)
}
