package mailstream

import (
	"context"
	"sort"
	"sync"
	"time"
)

// One mutation lease is shared by all server identities. Unknown results block
// further collection on the same physical account, not independent accounts.
// A timeout never grants storage credit. Only the later physical audit does.
type ReclamationCoordinator struct {
	mu                sync.Mutex
	state             ReclamationSnapshot
	active            bool
	borrowed          map[*mailAccountState]bool
	waiting           []*mailAccountState
	quarantines       map[string]*reclamationFailure
	sessions          map[*IMAPLink]bool
	pendingHandshakes map[*IMAPLink]int
	quietSince        time.Time
	idleStop          context.CancelFunc
	stageStarted      time.Time
	recoveryOwner     *mailAccountState
	recoveryUntil     time.Time
	recoveryTurns     int
}
type reclamationFailure struct {
	owner                 *mailAccountState
	folder, stage, reason string
	retryAt               time.Time
	failures              uint
}
type ReclamationSnapshot struct {
	StageElapsedMS      int64                   `json:"stage_elapsed_ms"`
	LastStage           string                  `json:"last_stage,omitempty"`
	LastStageDurationMS int64                   `json:"last_stage_duration_ms,omitempty"`
	Paused              bool                    `json:"paused"`
	Stage               string                  `json:"stage,omitempty"`
	Failure             string                  `json:"failure,omitempty"`
	Completed           uint64                  `json:"completed"`
	Folder              string                  `json:"folder,omitempty"`
	RetryAtMS           int64                   `json:"retry_at_ms,omitempty"`
	Quarantines         []ReclamationQuarantine `json:"quarantined_accounts,omitempty"`
}
type ReclamationQuarantine struct {
	Account   string `json:"account"`
	Folder    string `json:"folder"`
	Stage     string `json:"stage"`
	Failure   string `json:"failure"`
	RetryAtMS int64  `json:"retry_at_ms"`
}

func NewReclamationCoordinator() *ReclamationCoordinator {
	return &ReclamationCoordinator{quietSince: time.Now()}
}
func reclamationAccountKey(a *mailAccountState) string {
	if len(a.storageKey) > 0 {
		return string(a.storageKey)
	}
	return string(retentionKey(a.config))
}

// Routing aliases are not physical-account identities. A stopped owner can be
// replaced only by the same namespace on the same physical mailbox.
func (c *ReclamationCoordinator) failureLocked(a *mailAccountState) *reclamationFailure {
	f := c.quarantines[reclamationAccountKey(a)]
	if f != nil && f.owner != a && f.owner.ctx.Err() != nil && f.owner.link.identity == a.link.identity {
		f.owner = a
	}
	return f
}
func (c *ReclamationCoordinator) permittedLocked(a *mailAccountState, folder string) bool {
	f := c.failureLocked(a)
	return f == nil || f.owner == a && !time.Now().Before(f.retryAt) && (folder == "" || folder == f.folder)
}
func (c *ReclamationCoordinator) permitted(a *mailAccountState, folder string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.permittedLocked(a, folder)
}
func (c *ReclamationCoordinator) retryFolder(a *mailAccountState) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.failureLocked(a); f != nil && f.owner == a {
		return f.folder
	}
	return ""
}
func (c *ReclamationCoordinator) acquire(a *mailAccountState) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.permittedLocked(a, "") {
		return false
	}
	found := false
	for _, owner := range c.waiting {
		found = found || owner == a
	}
	if !found {
		c.waiting = append(c.waiting, a)
	}
	live := c.waiting[:0]
	for _, owner := range c.waiting {
		if owner.ctx.Err() == nil && !owner.parking.Load() && c.permittedLocked(owner, "") {
			live = append(live, owner)
		}
	}
	c.waiting = live

	if c.active || len(c.waiting) == 0 {
		return false
	}
	preferred := c.recoveryOwner
	if preferred != nil && (time.Now().After(c.recoveryUntil) || preferred.ctx.Err() != nil || preferred.parking.Load() || !c.permittedLocked(preferred, "")) {
		c.recoveryOwner = nil
		preferred = nil
		c.recoveryTurns = 0
	}
	chosen := 0
	if preferred != nil {
		if c.recoveryTurns < 2 {
			chosen = -1
			for i, owner := range c.waiting {
				if owner == preferred {
					chosen = i
					break
				}
			}
			// Prefer a recovery owner only among actors actually requesting work.
			// Its returned writer and its 500 ms scheduling delay must not reserve an
			// idle global lease while other accounts can release physical capacity.
			if chosen < 0 {
				chosen = 0
			}
		} else {
			for i, owner := range c.waiting {
				if owner != preferred {
					chosen = i
					break
				}
			}
		}
	}
	if c.waiting[chosen] != a {
		return false
	}
	c.waiting = append(c.waiting[:chosen], c.waiting[chosen+1:]...)
	if preferred != nil && a == preferred {
		c.recoveryTurns++
	} else {
		c.recoveryTurns = 0
	}
	c.active = true
	return true
}
func (c *ReclamationCoordinator) preferRecovery(a *mailAccountState, continuing bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !continuing {
		if c.recoveryOwner == a {
			c.recoveryOwner = nil
			c.recoveryTurns = 0
		}
		return
	}
	if c.recoveryOwner == nil || c.recoveryOwner == a {
		c.recoveryOwner = a
		c.recoveryUntil = time.Now().Add(2500 * time.Millisecond)
	}
}

// Revisit a ready recovery owner promptly instead of waiting a complete
// account round. The mutation lease still admits ordinary FIFO work after two
// preferred turns; this helper never acquires a writer or a mutation lease.
func (c *ReclamationCoordinator) recoveryCandidate(l *IMAPLink) *mailAccountState {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.recoveryOwner
	if c.active || a == nil || a.link != l || time.Now().After(c.recoveryUntil) || a.ctx.Err() != nil || a.parking.Load() || !c.permittedLocked(a, "") {
		return nil
	}
	return a
}

func (c *ReclamationCoordinator) release() { c.mu.Lock(); c.active = false; c.mu.Unlock() }
func (c *ReclamationCoordinator) stage(stage string) {
	c.mu.Lock()
	c.recordStageLocked(stage)
	c.mu.Unlock()
}
func (c *ReclamationCoordinator) recordStageLocked(stage string) {
	if !c.stageStarted.IsZero() {
		c.state.LastStage = c.state.Stage
		c.state.LastStageDurationMS = time.Since(c.stageStarted).Milliseconds()
	}
	c.state.Stage = stage
	c.stageStarted = time.Now()
}
func (c *ReclamationCoordinator) pause(reason string, a *mailAccountState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.quarantines == nil {
		c.quarantines = map[string]*reclamationFailure{}
	}
	key := reclamationAccountKey(a)
	f := c.quarantines[key]
	if f == nil {
		f = &reclamationFailure{}
		c.quarantines[key] = f
	}
	if c.recoveryOwner == a {
		c.recoveryOwner = nil
		c.recoveryTurns = 0
	}
	f.owner, f.folder, f.stage, f.reason = a, c.state.Folder, c.state.Stage, reason
	f.failures = min(f.failures+1, 6)
	f.retryAt = time.Now().Add(time.Second * time.Duration(1<<f.failures))
}
func (c *ReclamationCoordinator) completed(a *mailAccountState, folder string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Completed++
	c.recordStageLocked("complete")
	if f := c.failureLocked(a); f != nil && f.owner == a && f.folder == folder {
		delete(c.quarantines, reclamationAccountKey(a))
	}
}
func (c *ReclamationCoordinator) snapshot() ReclamationSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.state
	if c.active && !c.stageStarted.IsZero() {
		s.StageElapsedMS = time.Since(c.stageStarted).Milliseconds()
	}
	s.Paused = len(c.quarantines) > 0
	for _, f := range c.quarantines {
		s.Quarantines = append(s.Quarantines, ReclamationQuarantine{f.owner.config.ID, f.folder, f.stage, f.reason, f.retryAt.UnixMilli()})
		if s.RetryAtMS == 0 || f.retryAt.UnixMilli() < s.RetryAtMS {
			s.Failure, s.RetryAtMS = f.reason, f.retryAt.UnixMilli()
			if !c.active {
				s.Stage, s.Folder = f.stage, f.folder
			}
		}
	}
	sort.Slice(s.Quarantines, func(i, j int) bool {
		if s.Quarantines[i].Account != s.Quarantines[j].Account {
			return s.Quarantines[i].Account < s.Quarantines[j].Account
		}
		return s.Quarantines[i].Folder < s.Quarantines[j].Folder
	})
	return s
}
func (c *ReclamationCoordinator) idleLease(a *mailAccountState, cancel context.CancelFunc) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.failureLocked(a)
	// A failed folder in an inactive namespace still needs its fenced audit
	// while another namespace uses this physical account. Ordinary historical
	// sweeps remain deferred; otherwise the retry would be stranded forever.
	retry := f != nil && f.owner == a && f.folder != "" && !time.Now().Before(f.retryAt)
	if len(c.pendingHandshakes) != 0 || len(c.sessions) != 0 && !retry || c.active || !retry && !c.quietSince.IsZero() && time.Since(c.quietSince) < 5*time.Second || !c.permittedLocked(a, "") {
		return false
	}
	c.active = true
	c.idleStop = cancel
	return true
}
func (c *ReclamationCoordinator) endIdle() {
	c.mu.Lock()
	c.active = false
	c.idleStop = nil
	c.mu.Unlock()
}
