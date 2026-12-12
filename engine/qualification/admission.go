package qualification

import (
	"errors"
	"fmt"
	"time"
)

// RoleMask is observed connection ownership in a local fixed-grant fixture.
// This is evidence from the runner, not production admission policy.
type RoleMask uint8

const (
	RoleControlReader RoleMask = 1 << iota
	RoleControlWriter
	RoleDataReader
	RoleDataWriter
	RoleAll = RoleControlReader | RoleControlWriter | RoleDataReader | RoleDataWriter
)

// Up and Down count receiver-verified useful bytes credited to this interval.
// When workload origins are recorded, exclude deliveries originating in prior
// phases, as InspectDemand does; those remain in the separate origin ledger.
type AccountUse struct {
	Account                  int
	Granted                  bool
	ClientRoles, ServerRoles RoleMask
	Up, Down                 uint64
}
type AdmissionSample struct {
	Start            time.Duration
	UnexpectedLogins int
	Accounts         []AccountUse
}
type accountCounts struct{ up, down bool }

// AdmissionReport preserves observed missing roles and unused grants instead
// of discarding a slow historical run. Malformed or out-of-contract rosters
// are still invalid evidence.
type AdmissionReport struct {
	MissingRoleSamples      int
	UnusedAccountDirections int
}

// InspectFixedGrant validates complete fixed-grant observations. It separates
// observed availability defects from malformed evidence. The runner, not this
// verifier, is responsible for gathering independent observations.
func InspectFixedGrant(c Campaign, samples []AdmissionSample) (r AdmissionReport, err error) {
	if err := c.Validate(); err != nil {
		return r, err
	}
	s := c.Scenario
	if len(samples) != int(s.Duration/s.Step) {
		return r, errors.New("incomplete admission sample grid")
	}
	used := make([]accountCounts, s.Accounts)
	phase := 0
	for i, sample := range samples {
		if sample.Start != time.Duration(i)*s.Step || sample.UnexpectedLogins != 0 || len(sample.Accounts) != c.ConfiguredAccounts {
			return r, errors.New("invalid admission sample")
		}
		w := c.Workloads[phase]
		if sample.Start >= w.Until {
			r.UnusedAccountDirections += countUnused(w, used)
			clear(used)
			phase++
			w = c.Workloads[phase]
		}
		seen := make([]bool, c.ConfiguredAccounts+1)
		for _, a := range sample.Accounts {
			if a.Account < 1 || a.Account > c.ConfiguredAccounts || seen[a.Account] || a.ClientRoles&^RoleAll != 0 || a.ServerRoles&^RoleAll != 0 {
				return r, errors.New("invalid or duplicate account observation")
			}
			seen[a.Account] = true
			expected := a.Account <= s.Accounts
			if a.Granted != expected {
				return r, fmt.Errorf("incorrect fixed grant for account %d", a.Account)
			}
			if expected {
				if sample.Start >= s.Warmup && (a.ClientRoles != RoleAll || a.ServerRoles != RoleAll) {
					r.MissingRoleSamples++
				}
				if a.Up > 0 {
					used[a.Account-1].up = true
				}
				if a.Down > 0 {
					used[a.Account-1].down = true
				}
			} else {
				// Unallocated provider identities may retain only warm control readers.
				clientAllowed := RoleMask(0)
				if sample.Start < s.Warmup {
					clientAllowed = RoleControlReader
				}
				if a.ClientRoles&^clientAllowed != 0 || a.ServerRoles&^RoleControlReader != 0 || a.Up != 0 || a.Down != 0 {
					return r, fmt.Errorf("unallocated account %d carried data or held a writer", a.Account)
				}
			}
		}
	}
	r.UnusedAccountDirections += countUnused(c.Workloads[phase], used)
	return r, nil
}

// Use presence flags rather than potentially overflowing byte sums.
func countUnused(w Workload, used []accountCounts) int {
	n := 0
	for _, u := range used {
		if w.Up.Saturated && !u.up {
			n++
		}
		if w.Down.Saturated && !u.down {
			n++
		}
	}
	return n
}

func VerifyFixedGrant(c Campaign, samples []AdmissionSample) error {
	r, err := InspectFixedGrant(c, samples)
	if err != nil {
		return err
	}
	if r.MissingRoleSamples != 0 || r.UnusedAccountDirections != 0 {
		return fmt.Errorf("incomplete active role or account utilization: %+v", r)
	}
	return nil
}

// GateFixedGrantCampaign is the stronger fixed-grant verdict. Metric-only
// GateCampaign is useful for report analysis but is not full fixed-grant
// acceptance without this account evidence.
func GateFixedGrantCampaign(c Campaign, e Evidence, samples []AdmissionSample, p CampaignPolicy) (CampaignReport, error) {
	if err := VerifyFixedGrant(c, samples); err != nil {
		return CampaignReport{}, err
	}
	report, err := GateCampaign(c, e, p)
	if err != nil {
		return report, err
	}
	return report, reconcileAdmissionBytes(e, samples)
}

// Check the same accounting boundary for an absolute gate and both sides of
// a paired comparison. This accepts complete low-performing evidence but
// never contradictory account totals. Subtraction also detects overflow.
func reconcileAdmissionBytes(e Evidence, samples []AdmissionSample) error {
	if len(samples) != len(e.Intervals) {
		return errors.New("admission and receiver grids differ")
	}
	for i, sample := range samples {
		remaining := e.Intervals[i]
		if sample.Start != remaining.Start {
			return errors.New("admission and receiver interval clocks differ")
		}
		for _, a := range sample.Accounts {
			if a.Up > remaining.Up || a.Down > remaining.Down {
				return fmt.Errorf("account bytes exceed receiver bytes at %s", sample.Start)
			}
			remaining.Up -= a.Up
			remaining.Down -= a.Down
		}
		if remaining.Up != 0 || remaining.Down != 0 {
			return fmt.Errorf("unattributed receiver bytes at %s", sample.Start)
		}
	}
	return nil
}
