package qualification

import (
	"testing"
	"time"
)

func admissionFixture(c Campaign) []AdmissionSample {
	var out []AdmissionSample
	for at := time.Duration(0); at < c.Scenario.Duration; at += c.Scenario.Step {
		s := AdmissionSample{Start: at}
		for i := 1; i <= c.ConfiguredAccounts; i++ {
			a := AccountUse{Account: i, Granted: i <= c.Scenario.Accounts}
			if a.Granted {
				a.ClientRoles = RoleAll
				a.ServerRoles = RoleAll
				// Match the two granted accounts in campaignFixture.
				if at >= 2*time.Second {
					a.Up, a.Down = 12_500_000, 12_500_000
				}
			} else {
				a.ServerRoles = RoleControlReader
			}
			s.Accounts = append(s.Accounts, a)
		}
		out = append(out, s)
	}
	return out
}
func TestFixedGrantRejectsUnallocatedWork(t *testing.T) {
	c, e := campaignFixture(t)
	s := admissionFixture(c)
	if _, err := GateFixedGrantCampaign(c, e, s, campaignPolicy); err != nil {
		t.Fatal(err)
	}
	s[3].Accounts[2].ClientRoles = RoleDataWriter
	if _, err := GateFixedGrantCampaign(c, e, s, campaignPolicy); err == nil {
		t.Fatal("unallocated writer accepted")
	}
}
func TestFixedGrantRejectsMissingRoleAndUnexpectedLogin(t *testing.T) {
	c, _ := campaignFixture(t)
	s := admissionFixture(c)
	s[2].Accounts[0].ClientRoles = RoleControlReader
	if err := VerifyFixedGrant(c, s); err == nil {
		t.Fatal("partial active account accepted")
	}
	s = admissionFixture(c)
	s[1].UnexpectedLogins = 1
	if err := VerifyFixedGrant(c, s); err == nil {
		t.Fatal("unexpected login ignored")
	}
	s = admissionFixture(c)
	s[1].Accounts[1].Account = 1
	if err := VerifyFixedGrant(c, s); err == nil {
		t.Fatal("duplicate account accepted")
	}
}
func TestFixedGrantRequiresUsefulAccountBytes(t *testing.T) {
	c, _ := campaignFixture(t)
	s := admissionFixture(c)
	for i := 2; i < len(s); i++ {
		s[i].Accounts[1].Down = 0
	}
	if err := VerifyFixedGrant(c, s); err == nil {
		t.Fatal("idle granted account hidden by aggregate")
	}
	s = admissionFixture(c)
	s = s[:len(s)-1]
	if err := VerifyFixedGrant(c, s); err == nil {
		t.Fatal("missing admission sample ignored")
	}
}

func TestFixedGrantReconcilesReceiverIntervals(t *testing.T) {
	c, e := campaignFixture(t)
	for _, tc := range []struct {
		name   string
		change func([]AdmissionSample)
	}{
		{"underreported", func(s []AdmissionSample) { s[2].Accounts[1].Up-- }},
		{"overreported", func(s []AdmissionSample) { s[3].Accounts[0].Down++ }},
		{"offsetting intervals", func(s []AdmissionSample) { s[2].Accounts[0].Down--; s[3].Accounts[0].Down++ }},
		{"overflow", func(s []AdmissionSample) {
			s[3].Accounts[0].Up = ^uint64(0)
			s[3].Accounts[1].Up = e.Intervals[3].Up + 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := admissionFixture(c)
			tc.change(s)
			if _, err := GateFixedGrantCampaign(c, e, s, campaignPolicy); err == nil {
				t.Fatal("contradictory byte totals accepted")
			}
		})
	}
}
