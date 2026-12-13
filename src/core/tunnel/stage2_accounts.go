package tunnel

import (
	"slices"

	"itom.local/core/accountpolicy"
	"itom.local/engine/conductor"
)

// Called under the admission lock, after authentication. The server already
// holds a worst-case provider slot per admitted identity. The physical limits
// below account for both endpoints independently (four roles per endpoint).
// Grant changes still go through the authenticated, joined grant transaction.
func (a *sessionAdmission) planAuthenticatedAccounts() map[string][]string {
	result := make(map[string][]string, len(a.order))
	var budget conductor.ProfileBudget
	if len(a.order) == 0 || len(a.order) > conductor.ProfileUsers || len(a.accounts) > len(budget.PerAccount) {
		return result
	}
	budget.Count = len(a.accounts)
	for i := range a.accounts {
		budget.PerAccount[i] = conductor.RolesPerAccount * len(a.order)
		budget.Sockets += budget.PerAccount[i]
	}
	var demand conductor.ProfileDemand
	var prev conductor.AccountPlan
	for i, id := range a.order {
		var eligible conductor.Accounts
		for j, name := range a.accounts {
			if a.eligible(id, name) {
				eligible |= 1 << j
			}
		}
		n := accountpolicy.Baseline(eligible.Count(), i, a.ceilings[id])
		// Generation is local to this one synchronous plan. No handle or grant
		// from the planner outlives the admission transaction.
		demand[i] = conductor.AccountDemand{User: i, Generation: 1, Target: n, Allowed: eligible, Share: true}
		for _, name := range a.grants[id] {
			if prev.Primary[i].Count() >= n {
				break
			}
			j := slices.Index(a.accounts, name)
			if j >= 0 && eligible&(1<<j) != 0 {
				prev.Primary[i] |= 1 << j
			}
		}
	}
	plan, err := conductor.PlanAccounts(budget, demand, prev)
	if err != nil {
		return result
	}
	for i, id := range a.order {
		mask := plan.Granted(i)
		// Keep the storage preference order when moving back to mailbox IDs.
		for _, list := range [][]string{a.grants[id], a.accounts} {
			for _, name := range list {
				if j := slices.Index(a.accounts, name); j >= 0 && mask&(1<<j) != 0 {
					result[id] = append(result[id], name)
					mask &^= 1 << j
				}
			}
		}
	}
	return result
}

const maxPlanUsers = conductor.ProfileUsers
const maxPlanAccounts = len(conductor.ProfileBudget{}.PerAccount)
