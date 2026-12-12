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

// Up and Down count unique useful bytes credited at the receiver in this
// interval, using the same clock and delivery boundary as Interval.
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

// VerifyFixedGrant checks that the actual account roster and role use match
// the declared fixed-grant campaign. Each saturated phase must use every
// granted account in its saturated directions. The runner must supply these
// samples from authenticated endpoint and provider observations; merely
// populating this structure does not prove that the observations are genuine.
func VerifyFixedGrant(c Campaign, samples []AdmissionSample) error {
	if err := c.Validate(); err != nil {
		return err
	}
	s := c.Scenario
	if len(samples) != int(s.Duration/s.Step) {
		return errors.New("incomplete admission sample grid")
	}
	used := make([]accountCounts, s.Accounts)
	phase := 0
	for i, sample := range samples {
		if sample.Start != time.Duration(i)*s.Step || sample.UnexpectedLogins != 0 || len(sample.Accounts) != c.ConfiguredAccounts {
			return errors.New("invalid admission sample")
		}
		w := c.Workloads[phase]
		if sample.Start >= w.Until {
			if err := checkAccountUse(w, used); err != nil {
				return err
			}
			clear(used)
			phase++
			w = c.Workloads[phase]
		}
		seen := make([]bool, c.ConfiguredAccounts+1)
		for _, a := range sample.Accounts {
			if a.Account < 1 || a.Account > c.ConfiguredAccounts || seen[a.Account] || a.ClientRoles&^RoleAll != 0 || a.ServerRoles&^RoleAll != 0 {
				return errors.New("invalid or duplicate account observation")
			}
			seen[a.Account] = true
			expected := a.Account <= s.Accounts
			if a.Granted != expected {
				return fmt.Errorf("incorrect fixed grant for account %d", a.Account)
			}
			if expected {
				if sample.Start >= s.Warmup && (a.ClientRoles != RoleAll || a.ServerRoles != RoleAll) {
					return fmt.Errorf("missing active role for account %d", a.Account)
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
					return fmt.Errorf("unallocated account %d carried data or held a writer", a.Account)
				}
			}
		}
	}
	return checkAccountUse(c.Workloads[phase], used)
}

// Use presence flags rather than potentially overflowing byte sums.
func checkAccountUse(w Workload, used []accountCounts) error {
	for i, u := range used {
		if (w.Up.Saturated && !u.up) || (w.Down.Saturated && !u.down) {
			return fmt.Errorf("account %d unused in saturated phase", i+1)
		}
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
	// Both grids have been validated. Subtraction makes over-counting
	// detectable even when the sum of account counters would overflow.
	for i, sample := range samples {
		remaining := e.Intervals[i]
		for _, a := range sample.Accounts {
			if a.Up > remaining.Up || a.Down > remaining.Down {
				return report, fmt.Errorf("account bytes exceed receiver bytes at %s", sample.Start)
			}
			remaining.Up -= a.Up
			remaining.Down -= a.Down
		}
		if remaining.Up != 0 || remaining.Down != 0 {
			return report, fmt.Errorf("unattributed receiver bytes at %s", sample.Start)
		}
	}
	return report, nil
}
