package tunnel

import (
	mailstream "itom.local/mailstream"
	"slices"
	"time"
)

// A single blocked account can persist for many seconds while collection
// retries. Rotate at most one such account per 30 seconds, after three fresh
// observations. No debt is forgiven; the existing grant handshake handles
// make-before-break and the normal account count remains unchanged.
const storageGrantCooldown = 30 * time.Second
const storageGrantMinimumHeadroom = 8 << 20

type storageGrantWatch struct {
	blocked     map[string]int
	unavailable map[string]int
	last        time.Time
}

func (a *sessionAdmission) observeStorage(identity string, mail mailstream.MailSnapshot, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	grant := a.grants[identity]
	if len(a.accounts) < 2 || a.owners[identity] == 0 || len(grant) < 2 || !mail.GrantNegotiated {
		return false
	}
	// During an unfinished change only repair availability; never rotate for
	// storage pressure. Preserve the union until the next acknowledged grant.
	changing := mail.GrantChanging
	if !changing && mail.AllocatedAccounts != len(grant) {
		return false
	}
	inventory := make(map[string]mailstream.MailAccountSnapshot, len(mail.Lines))
	for _, line := range mail.Lines {
		inventory[line.Account] = line
		if !changing && line.Allocated != slices.Contains(grant, line.Account) {
			return false
		}
	}
	if a.storage == nil {
		a.storage = map[string]*storageGrantWatch{}
	}
	w := a.storage[identity]
	if w == nil {
		w = &storageGrantWatch{blocked: map[string]int{}, unavailable: map[string]int{}}
		a.storage[identity] = w
	}
	for _, id := range grant {
		line, ok := inventory[id]
		if !ok {
			return false
		}
		// The server keeps its readers warm even when the client parks accounts.
		if !line.Ready || line.PeerUnavailable {
			w.unavailable[id]++
		} else {
			delete(w.unavailable, id)
		}
		if line.BulkHeadroomBytes < 512<<10 || line.BulkBlocked && (line.StoragePressure || line.PeerStoragePressure) {
			w.blocked[id]++
		} else {
			delete(w.blocked, id)
		}
	}
	// Build the preference list at most once per repair. A healthy tick
	// needs neither the occupied set nor a sorted copy of the snapshot.
	var next []string
	var ranked []string
	var occupied map[string]bool
	pick := func(old string, storage, shared bool) string {
		if occupied == nil {
			occupied = make(map[string]bool, len(a.accounts))
			for _, g := range a.grants {
				for _, id := range g {
					occupied[id] = true
				}
			}
			ranked = preferredGrantAccounts(mail.Lines)
		}
		for _, id := range ranked {
			line := inventory[id]
			if !a.eligible(identity, id) || occupied[id] != shared || !slices.Contains(a.accounts, id) || !line.Ready || line.Failure != "" || line.BulkBlocked || line.PeerStoragePressure || line.PeerUnavailable || line.BulkHeadroomBytes < storageGrantMinimumHeadroom {
				continue
			}
			if shared && (slices.Contains(grant, id) || slices.Contains(next, id)) {
				continue
			}
			if storage && line.BulkHeadroomBytes-inventory[old].BulkHeadroomBytes < storageGrantMinimumHeadroom {
				continue
			}
			return id
		}
		return ""
	}
	// Keep healthy members. Prefer exclusive spares, and share only to
	// restore the two-account floor within pre-reserved participant slots.
	// Never publish an unpreparable singleton or alter another user's grant.
	replaced := false
	for i, id := range grant {
		if w.unavailable[id] < 3 {
			continue
		}
		if !replaced {
			next = slices.Clone(grant)
			replaced = true
		}
		spare := pick(id, false, false)
		next[i] = spare
		if spare != "" {
			occupied[spare] = true
		}
	}
	if replaced {
		next = slices.DeleteFunc(next, func(id string) bool { return id == "" })
		for len(next) < 2 {
			spare := pick("", false, true)
			if spare == "" {
				return false
			}
			next = append(next, spare)
		}
	}
	if !replaced {
		if changing {
			return false
		}
		if !w.last.IsZero() && now.Sub(w.last) < storageGrantCooldown {
			return false
		}
		worst := -1
		for i, id := range grant {
			if w.blocked[id] >= 3 && (worst < 0 || inventory[id].BulkHeadroomBytes < inventory[grant[worst]].BulkHeadroomBytes) {
				worst = i
			}
		}
		if worst < 0 {
			return false
		}
		spare := pick(grant[worst], true, false)
		if spare == "" {
			return false
		}
		next = slices.Clone(grant)
		next[worst] = spare
	}
	a.grants[identity] = next
	w.last = now
	clear(w.blocked)
	clear(w.unavailable)
	return true
}
