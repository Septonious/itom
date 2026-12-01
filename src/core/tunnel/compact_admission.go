package tunnel

import (
	"itom.local/core/accountpolicy"
	"itom.local/core/servercfg"
	"itom.local/mailstream"
	"itom.local/mailstream/v160"
	"slices"
	"sync"
)

// Every admitted pair owns four role sockets on each peer. One warm server
// reader is borrowed by the first pair; unused accounts retain that socket.
// Reserve the two bootstrap sockets before opening the server candidate.
// Grants are static until authenticated live draining is implemented.
type compactAdmission struct {
	mu         sync.Mutex
	accounts   []string
	limits     servercfg.Transport
	grants     map[v160.Key][]string
	candidates map[v160.Key]string
	uses       map[string]int
}

func newCompactAdmission(accounts []mailstream.MailAccount, limits servercfg.Transport) *compactAdmission {
	a := &compactAdmission{limits: limits, grants: make(map[v160.Key][]string), candidates: make(map[v160.Key]string), uses: make(map[string]int)}
	for _, x := range accounts {
		a.accounts = append(a.accounts, x.ID)
	}
	return a
}
func (a *compactAdmission) pending(id string, except v160.Key) int {
	n := 0
	for k, v := range a.candidates {
		if v == id && k != except {
			n++
		}
	}
	return n
}
func (a *compactAdmission) known(id string) bool {
	for _, v := range a.accounts {
		if id == v {
			return true
		}
	}
	return false
}
func (a *compactAdmission) endpointCount() int {
	n := len(a.candidates)
	for _, id := range a.accounts {
		n += max(1, 4*a.uses[id])
	}
	return n
}
func (a *compactAdmission) reserve(key v160.Key, id string) (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !key.Valid() || !a.known(id) || a.grants[key] != nil || a.candidates[key] != "" {
		return nil, mailstream.ErrBusy
	}
	if max(1, 8*a.uses[id])+2*(a.pending(id, v160.Key{})+1) > a.limits.AccountSessions || a.endpointCount()+1 > a.limits.EndpointConnections {
		return nil, mailstream.ErrBusy
	}
	a.candidates[key] = id
	var once sync.Once
	return func() { once.Do(func() { a.mu.Lock(); delete(a.candidates, key); a.mu.Unlock() }) }, nil
}
func (a *compactAdmission) acquire(key v160.Key, bootstrap string) ([]string, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.candidates[key] != bootstrap || a.grants[key] != nil {
		return nil, nil, mailstream.ErrBusy
	}
	users := map[v160.UserID]bool{key.User: true}
	sameUser := false
	for k := range a.grants {
		users[k.User] = true
		sameUser = sameUser || k.User == key.User
	}
	count := accountpolicy.BaselineCount(len(a.accounts), len(users), 0)
	if a.limits.MaxGrantAccounts > 0 {
		count = min(count, a.limits.MaxGrantAccounts)
	}
	can := func(id string) bool { return 8*(a.uses[id]+1)+2*a.pending(id, key) <= a.limits.AccountSessions }
	if !can(bootstrap) {
		return nil, nil, mailstream.ErrBusy
	}
	exclusive := 0
	for _, id := range a.accounts {
		if a.uses[id] == 0 && can(id) {
			exclusive++
		}
	}
	// On controller-managed profiles prefer a disjoint grant over sharing an
	// already busy physical account, even if rounding gives one fewer path.
	// A busy bootstrap can be retried on an unused account by the client.
	passes := 2
	if accountpolicy.ControllerEnabled(len(a.accounts)) && len(a.grants) > 0 && exclusive >= accountpolicy.MinimumGrantAccounts {
		if a.uses[bootstrap] != 0 {
			return nil, nil, mailstream.ErrBusy
		}
		count = min(count, exclusive)
		passes = 1
	}
	ids := []string{bootstrap}
	for pass := 0; pass < passes; pass++ {
		for _, id := range a.accounts {
			if id != bootstrap && len(ids) < count && can(id) && ((a.uses[id] == 0) == (pass == 0)) {
				ids = append(ids, id)
			}
		}
	}
	floor := count
	if sameUser && accountpolicy.ControllerEnabled(len(a.accounts)) {
		floor = accountpolicy.MinimumGrantAccounts
	}
	if len(ids) < floor {
		return nil, nil, mailstream.ErrBusy
	}
	endpoint := a.endpointCount() - 1
	for _, id := range ids {
		if a.uses[id] == 0 {
			endpoint += 3
		} else {
			endpoint += 4
		}
	}
	if endpoint > a.limits.EndpointConnections {
		return nil, nil, mailstream.ErrBusy
	}
	delete(a.candidates, key)
	a.grants[key] = ids
	for _, id := range ids {
		a.uses[id]++
	}
	var once sync.Once
	return append([]string(nil), ids...), func() {
		once.Do(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			for _, id := range a.grants[key] {
				a.uses[id]--
			}
			delete(a.grants, key)
		})
	}, nil
}

// reserveNext extends a live grant under the same physical socket constraints
// as initial admission. Already assigned streams and grants never move.
func (a *compactAdmission) reserveNext(key v160.Key, demand bool) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids := a.grants[key]
	if len(ids) == 0 {
		return ""
	}
	users := make(map[v160.UserID]bool)
	for k := range a.grants {
		users[k.User] = true
	}
	goal := accountpolicy.BaselineCount(len(a.accounts), len(users), 0)
	if demand {
		goal = len(a.accounts)
	}
	if a.limits.MaxGrantAccounts > 0 {
		goal = min(goal, a.limits.MaxGrantAccounts)
	}
	if len(ids) >= goal {
		return ""
	}
	for pass := 0; pass < 2; pass++ {
		for _, id := range a.accounts {
			shared := a.uses[id] > 0
			if shared != (pass == 1) || (shared && !demand) || slices.Contains(ids, id) || a.pending(id, key) > 0 {
				continue
			}
			extra := 3
			if shared {
				extra = 4
			}
			if 8*(a.uses[id]+1) > a.limits.AccountSessions || a.endpointCount()+extra > a.limits.EndpointConnections {
				continue
			}
			a.grants[key] = append(ids, id)
			a.uses[id]++
			return id
		}
	}
	return ""
}
