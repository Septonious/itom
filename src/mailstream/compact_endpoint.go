package mailstream

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"itom.local/mailstream/v160"
)

// CompactEndpointOptions describes a discovery/admission owner. The caller
// supplies the shared durable registry and accounts; no per-user ledger is
// created by the server. Admission must reserve physical socket capacity and
// include the bootstrap account in the authenticated grant.
type CompactEndpointOptions struct {
	Expand              func(v160.Key, bool) string
	ExpandDetailed      func(v160.Key, bool) CompactGrantDecision
	Admit               func(v160.Key, string) ([]string, func(), error)
	AdmitLimited        func(v160.Key, string, int) ([]string, int, func(), error)
	Connected           func(v160.Key, *Session)
	ConnectedConnection func(*CompactConnection)
	IdleTimeout         time.Duration
	Discovery           *CompactDiscovery
	ReserveCandidate    func(v160.Key, string) (func(), error)
	StartupFailure      func(v160.Key, string, error)
}

// CompactConnection owns the role sockets and session. The supplied registry
// remains owned by the caller. Close joins the application producer before
// attempting audited cleanup, preserving any uncertain durable reservations.
type CompactConnection struct {
	Session    *Session
	io         *compactSessionIO
	roles      []*compactMailbox
	configured []string
	accounts   map[string]MailAccount
	discovery  *CompactDiscovery
	borrowed   []string
	migration  sync.Mutex
	once       sync.Once
	closeErr   error
}

func (c *CompactConnection) Key() v160.Key { return c.io.candidate.lease.Key }
func (c *CompactConnection) Close() error {
	c.once.Do(func() {
		c.Session.Close()
		c.migration.Lock()
		defer c.migration.Unlock()
		// Cancellation can interrupt a command and close its role socket.
		// Do not claim cleanup if that socket is no longer usable.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c.closeErr = c.io.retire(ctx)
		if c.io.roster != nil {
			c.io.roster.closeJoined()
		}
		for _, m := range c.roles {
			m.close()
		}
		if c.closeErr != nil {
			retry, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			c.closeErr = recoverCompactLease(retry, c.io.candidate.owner.registry, c.io.candidate.lease, c.accounts, c.io.candidate.owner.client)
		}
		if c.discovery != nil {
			for _, id := range c.borrowed {
				c.discovery.release(id)
			}
		}
	})
	return c.closeErr
}

func compactAccountMap(accounts []MailAccount) (map[string]MailAccount, error) {
	if len(accounts) == 0 {
		return nil, v160.ErrProtocol
	}
	byID := make(map[string]MailAccount, len(accounts))
	physical := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		k := string(retentionKey(a))
		if !validIdentity(a.ID) || physical[k] {
			return nil, v160.ErrConflict
		}
		if _, exists := byID[a.ID]; exists {
			return nil, v160.ErrConflict
		}
		byID[a.ID] = a
		physical[k] = true
	}
	return byID, nil
}

func compactWait(ctx context.Context, op func() error) error {
	for {
		err := op()
		if err == nil {
			return nil
		}
		if !errors.Is(err, errCompactNotYetPublished) && !definitelyAbsent(err) {
			return err
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// Open exactly four distinct provider role sockets for every authenticated
// grant member. The bootstrap writer is already open. The connection lifetime
// is independent of the handshake deadline.
// Retry only disposable socket establishment, never CREATE or APPEND.
func openCompactStartupRole(startup, life context.Context, cfg MailAccount, r *v160.Registry, client bool) (*compactMailbox, error) {
	var err error
	for i := 0; i < 4; i++ {
		attempt, cancel := context.WithTimeout(startup, 2*time.Second)
		var m *compactMailbox
		m, err = openCompactMailboxAttempt(attempt, life, cfg, r, client)
		cancel()
		if err == nil {
			return m, nil
		}
		if startup.Err() != nil {
			return nil, startup.Err()
		}
		if !errors.Is(err, ErrClosed) {
			return nil, err
		}
		if i < 3 {
			select {
			case <-startup.Done():
				return nil, startup.Err()
			case <-time.After(time.Duration(1<<i) * 50 * time.Millisecond):
			}
		}
	}
	return nil, fmt.Errorf("compact startup socket account=%s: %w", cfg.ID, err)
}

func attachCompactEndpoint(startup, life context.Context, candidate *compactCandidate, byID map[string]MailAccount, dial func(context.Context, string, string) (net.Conn, error), discovery *CompactDiscovery, expand func(v160.Key, bool) string, detailed func(v160.Key, bool) CompactGrantDecision) (_ *CompactConnection, err error) {
	grant, err := parseCompactGrant(candidate.grant)
	if err != nil {
		return nil, err
	}
	if !grant[candidate.owner.id] {
		return nil, v160.ErrProtocol
	}
	for id := range grant {
		if _, ok := byID[id]; !ok {
			return nil, v160.ErrProtocol
		}
	}
	roles := []*compactMailbox{candidate.owner}
	var borrowed []string
	var rolesMu sync.Mutex
	defer func() {
		if err != nil {
			for _, m := range roles {
				m.close()
			}
			if discovery != nil {
				for _, id := range borrowed {
					discovery.release(id)
				}
			}
		}
	}()
	open := func(id string, count int, readerIndex int) ([]*compactMailbox, error) {
		result := make([]*compactMailbox, count)
		var borrowedRole bool
		if discovery != nil {
			m, borrow, e := discovery.claim(startup, id)
			if e != nil {
				return nil, e
			}
			if borrow {
				borrowedRole = true
				rolesMu.Lock()
				borrowed = append(borrowed, id)
				rolesMu.Unlock()
				result[readerIndex] = m
			}
		}
		// At most one new login per account on this endpoint. Different
		// accounts still initialize concurrently. This avoids four competing
		// TLS/LOGINs against the same provider mailbox and retry storms.
		var openErr error
		for i := range result {
			if result[i] != nil {
				continue
			}
			result[i], openErr = openCompactStartupRole(startup, life, byID[id], candidate.owner.registry, candidate.owner.client)
			if openErr != nil {
				break
			}
		}
		if borrowedRole && result[readerIndex] != nil {
			discovery.adopt(id, result[readerIndex])
		}
		rolesMu.Lock()
		for _, m := range result {
			if m != nil {
				roles = append(roles, m)
			}
		}
		rolesMu.Unlock()
		return result, openErr
	}
	// Dial independent account groups concurrently, with a bounded login burst.
	ids := []string{candidate.owner.id}
	for _, id := range strings.Split(string(candidate.grant), ",") {
		if id != candidate.owner.id {
			ids = append(ids, id)
		}
	}
	type openedRoles struct {
		roles []*compactMailbox
		err   error
	}
	opened := make([]openedRoles, len(ids))
	sem := make(chan struct{}, 4)
	var group sync.WaitGroup
	for i, id := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			select {
			case sem <- struct{}{}:
			case <-startup.Done():
				opened[i].err = startup.Err()
				return
			}
			defer func() { <-sem }()
			count, reader := 4, 1
			if i == 0 {
				count, reader = 3, 0
			}
			opened[i].roles, opened[i].err = open(id, count, reader)
		}()
	}
	group.Wait()
	for _, entry := range opened {
		if entry.err != nil {
			return nil, fmt.Errorf("compact attach role group: %w", entry.err)
		}
	}
	b := opened[0].roles
	b[0].mu.Lock()
	b[0].watchPeer = !candidate.owner.client
	b[0].mu.Unlock()
	io, err := newCompactSessionIO(candidate, b[0], b[1], b[2])
	if err != nil {
		return nil, err
	}
	// Preserve grant order for deterministic routing and diagnosis.
	for _, entry := range opened[1:] {
		r := entry.roles
		if e := io.addAccount(r[0], r[1], r[2], r[3], false); e != nil {
			return nil, e
		}
	}
	if err = startup.Err(); err != nil {
		return nil, err
	}
	// Keep lane addresses stable while existing I/O is outstanding.
	lanes := make([]compactIOLane, len(io.lanes), 2*len(byID))
	copy(lanes, io.lanes)
	io.lanes = lanes
	io.roster = &liveRoster{configs: byID, maximum: candidate.maxAccounts, discovery: discovery, expand: expand, expandDetailed: detailed, ready: make(chan openedAccount, 1), snapshots: make(chan chan []*compactMailbox)}
	s, _, err := newCompactApplicationSession(life, io, dial)
	if err != nil {
		return nil, err
	}
	configured := make([]string, 0, len(byID))
	for id := range byID {
		configured = append(configured, id)
	}
	slices.Sort(configured)
	physical := make(map[string]MailAccount, len(byID))
	for _, a := range byID {
		physical[string(retentionKey(a))] = a
	}
	return &CompactConnection{Session: s, io: io, roles: roles, configured: configured, accounts: physical, discovery: discovery, borrowed: borrowed}, nil
}

// ConnectCompactEndpoint is the real mailbox-driven client bootstrap. It does
// not receive a peer's folder/lease from a test harness. The first provisioned
// account is the deterministic bootstrap; any retry must use a fresh session.
func ConnectCompactEndpoint(startup, life context.Context, r *v160.Registry, user v160.UserID, psk []byte, accounts []MailAccount, progress ...func(string)) (*CompactConnection, error) {
	return ConnectCompactEndpointWithLimit(startup, life, r, user, psk, accounts, 0, progress...)
}

func ConnectCompactEndpointWithLimit(startup, life context.Context, r *v160.Registry, user v160.UserID, psk []byte, accounts []MailAccount, requestedMax int, progress ...func(string)) (_ *CompactConnection, err error) {
	report := func(stage string) {
		if len(progress) > 0 && progress[0] != nil {
			progress[0](stage)
		}
	}
	report("IMAP")
	byID, err := compactAccountMap(accounts)
	if err != nil || r == nil || !user.Valid() || len(psk) != 32 || requestedMax < 0 || requestedMax > len(accounts) {
		return nil, errors.Join(v160.ErrProtocol, err)
	}
	if err = r.RegisterUser(user); err != nil && !errors.Is(err, v160.ErrConflict) {
		return nil, err
	}
	owner, err := openCompactStartupRole(startup, life, accounts[0], r, true)
	if err != nil {
		return nil, err
	}
	var c *compactCandidate
	defer func() {
		if err != nil {
			if c != nil {
				err = c.fail(err)
			}
			owner.close()
			if c != nil {
				cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
				defer stop()
				physical := map[string]MailAccount{owner.account: accounts[0]}
				_ = recoverCompactLease(cleanup, r, c.lease, physical, true)
			}
		}
	}()
	report("NOISE")
	c, err = beginCompactClient(startup, owner, user, psk)
	if err != nil {
		return nil, err
	}
	c.requestedMax = requestedMax
	if err = compactWait(startup, func() error { return c.sendReady(startup) }); err != nil {
		return nil, err
	}
	if err = compactWait(startup, func() error {
		return c.finishReady(startup, func(raw []byte) error {
			grant, e := parseCompactGrant(raw)
			if e != nil {
				return e
			}
			if !grant[owner.id] {
				return v160.ErrProtocol
			}
			for id := range grant {
				if _, ok := byID[id]; !ok {
					return v160.ErrProtocol
				}
			}
			return nil
		})
	}); err != nil {
		return nil, err
	}
	report("ROSTER")
	return attachCompactEndpoint(startup, life, c, byID, nil, nil, nil, nil)
}

// ServeCompactEndpoint performs bounded discovery on the deterministic
// bootstrap account. An authenticated HELLO must precede opening a candidate
// writer. Each accepted key has an independent lifecycle and never replaces
// another device under the same user. Admission is checked after READY.
// The caller owns the endpoint-wide registry and physical-account allocator.
func ServeCompactEndpoint(ctx context.Context, r *v160.Registry, user v160.UserID, psk []byte, accounts []MailAccount, dial func(context.Context, string, string) (net.Conn, error), o CompactEndpointOptions) error {
	byID, err := compactAccountMap(accounts)
	if err != nil || r == nil || !user.Valid() || len(psk) != 32 || (o.Admit == nil && o.AdmitLimited == nil) {
		return errors.Join(v160.ErrProtocol, err)
	}
	if err = r.RegisterUser(user); err != nil && !errors.Is(err, v160.ErrConflict) {
		return err
	}
	life, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	var standalone *compactMailbox
	if o.Discovery == nil {
		standalone, err = openCompactMailbox(life, accounts[0], r, false)
		if err != nil {
			return err
		}
		defer standalone.close()
	}
	scanAccounts := accounts
	if o.Discovery == nil {
		scanAccounts = accounts[:1]
	}
	nextScan := make(map[string]time.Time)
	type attempt struct{ key v160.Key }
	ended := make(chan attempt, v160.MaxCandidates+v160.MaxUserSessions)
	active := make(map[v160.Key]bool)
	// A bounded cooldown prevents a stale/invalid CU from monopolizing
	// discovery without permanently blacklisting a not-yet-complete CREATE.
	seen := make(map[v160.Key]time.Time)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-life.Done():
			return life.Err()
		case a := <-ended:
			delete(active, a.key)
			seen[a.key] = time.Now()
		case <-tick.C:
			now := time.Now()
			for k, t := range seen {
				if now.Sub(t) > 30*time.Second {
					delete(seen, k)
				}
			}
			for _, cfg := range scanAccounts {
				if now.Before(nextScan[cfg.ID]) {
					continue
				}
				scanner := standalone
				var claimed bool
				if o.Discovery != nil {
					var e error
					scanner, claimed, e = o.Discovery.reader(life, cfg.ID)
					if e != nil {
						if life.Err() != nil {
							return life.Err()
						}
						nextScan[cfg.ID] = now.Add(time.Second)
						continue
					}
					if claimed {
						nextScan[cfg.ID] = now.Add(time.Second)
					}
				}
				if scanner == nil {
					continue
				}
				folders, e := scanner.listCompactBootstrap(life, user)
				if e != nil {
					if o.Discovery == nil {
						return e
					}
					continue
				}
				for _, f := range folders {
					if len(active) >= v160.MaxUserSessions || len(seen) >= v160.MaxAccountFolders {
						break
					}
					if active[f.Key] || !seen[f.Key].IsZero() {
						continue
					}
					// A borrowed CONTROL reader must never SELECT a different device's
					// folder; LIST is safe. The bounded candidate socket authenticates the
					// HELLO before allocating a lease or issuing CREATE in that case.
					if o.Discovery == nil {
						msg, e := scanner.readCompactMessage(life, f, 1, 0, 128)
						if e != nil {
							if !errors.Is(e, errCompactNotYetPublished) && !definitelyAbsent(e) {
								seen[f.Key] = now
							}
							continue
						}
						if _, _, e = v160.Accept(f.Key, psk, msg.body); e != nil {
							seen[f.Key] = now
							continue
						}
					}
					var releaseCandidate func()
					if o.ReserveCandidate != nil {
						releaseCandidate, e = o.ReserveCandidate(f.Key, cfg.ID)
						if e != nil {
							continue
						}
					}
					active[f.Key] = true
					wg.Add(1)
					go func(f v160.Folder, cfg MailAccount, releaseCandidate func()) {
						defer wg.Done()
						if releaseCandidate != nil {
							defer releaseCandidate()
						}
						defer func() {
							select {
							case ended <- attempt{f.Key}:
							case <-life.Done():
							}
						}()
						startup, stop := context.WithTimeout(life, 15*time.Second)
						defer stop()
						failure := func(stage string, err error) {
							if o.StartupFailure != nil {
								o.StartupFailure(f.Key, stage, err)
							}
						}
						owner, e := openCompactStartupRole(startup, life, cfg, r, false)
						if e != nil {
							failure("IMAP", e)
							return
						}
						// The admission lease is held until all role sockets are closed.
						// The candidate may fence itself while a provider command is still
						// unwinding; releasing socket capacity at that moment overbooks it.
						var heldRelease func()
						defer func() {
							if heldRelease != nil {
								heldRelease()
							}
						}()
						defer owner.close()
						var c *compactCandidate
						e = compactWait(startup, func() error {
							var acceptErr error
							c, acceptErr = acceptCompactBootstrap(startup, owner, f, psk)
							return acceptErr
						})
						if e != nil {
							failure("NOISE_ACCEPT", e)
							return
						}
						attached := false
						defer func() {
							if !attached {
								owner.close()
								cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
								defer stop()
								_ = recoverCompactLease(cleanup, r, c.lease, map[string]MailAccount{owner.account: cfg}, false)
							}
						}()

						if e = compactWait(startup, func() error {
							return c.confirmReadyWithLimit(startup, func(k v160.Key, requested int) ([]byte, int, func(), error) {
								var ids []string
								var effective int
								var release func()
								var e error
								if o.AdmitLimited != nil {
									ids, effective, release, e = o.AdmitLimited(k, owner.id, requested)
								} else if requested == 0 {
									ids, release, e = o.Admit(k, owner.id)
								} else {
									return nil, 0, nil, v160.ErrProtocol
								}
								heldRelease = release
								if e != nil {
									return nil, 0, nil, e
								}
								raw := []byte(strings.Join(ids, ","))
								grant, e := parseCompactGrant(raw)
								if e != nil || !grant[owner.id] {
									return nil, 0, nil, v160.ErrProtocol
								}
								for id := range grant {
									if _, ok := byID[id]; !ok {
										return nil, 0, nil, fmt.Errorf("%w: unknown account", v160.ErrProtocol)
									}
								}
								return raw, effective, nil, nil
							})
						}); e != nil {
							failure("NOISE_GRANT", e)
							_ = c.fail(e)
							if errors.Is(e, ErrBusy) {
								wait, stop := context.WithTimeout(life, 2*time.Second)
								defer stop()
								name, _ := f.Name()
								for wait.Err() == nil {
									owner.mu.Lock()
									done, le := owner.limit(wait)
									if le == nil {
										le = owner.verifyAbsent(name)
										done()
									}
									owner.mu.Unlock()
									if le == nil {
										break
									}
									select {
									case <-wait.Done():
									case <-time.After(50 * time.Millisecond):
									}
								}
							}
							return
						}
						conn, e := attachCompactEndpoint(startup, life, c, byID, dial, o.Discovery, o.Expand, o.ExpandDetailed)
						if e != nil {
							failure("ROSTER", e)
							_ = c.fail(e)
							return
						}
						attached = true
						defer conn.Close()
						stop()
						if o.ConnectedConnection != nil {
							o.ConnectedConnection(conn)
						}
						if o.Connected != nil {
							o.Connected(f.Key, conn.Session)
						}
						idle := o.IdleTimeout
						if idle <= 0 {
							idle = 30 * time.Second
						}
						watch := time.NewTicker(time.Second)
						defer watch.Stop()
						for {
							select {
							case <-life.Done():
								return
							case <-conn.Session.Done():
								return
							case <-watch.C:
								if time.Since(time.Unix(0, conn.Session.lastInbound.Load())) > idle {
									return
								}
							}
						}
					}(f, cfg, releaseCandidate)
				}
			}
		}
	}
}
