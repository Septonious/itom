package tunnel

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"itom.local/core/relay"
	"itom.local/core/servercfg"
	"itom.local/core/wire"
	mailstream "itom.local/mailstream"
)

func Serve(ctx context.Context, c servercfg.Config, dir string, log func(string)) error {
	return ServeManaged(ctx, c, dir, log, nil)
}
func ServeManaged(ctx context.Context, c servercfg.Config, dir string, log func(string), managed func(context.Context, servercfg.User, wire.Connect) (*net.TCPConn, bool, error)) error {
	return ServeManagedWithExit(ctx, c, dir, log, managed, nil)
}

// ServeManagedWithExit routes ordinary tunneled TCP via the optional authenticated
// exit. Admin and readiness endpoints stay local; IMAP never uses this dialer.
func ServeManagedWithExit(ctx context.Context, c servercfg.Config, dir string, log func(string), managed func(context.Context, servercfg.User, wire.Connect) (*net.TCPConn, bool, error), upstream *relay.Dialer) error {
	if upstream == nil {
		return ServeManagedWithRoute(ctx, c, dir, log, managed, nil)
	}
	return ServeManagedWithRoute(ctx, c, dir, log, managed, upstream)
}

func ServeManagedWithRoute(ctx context.Context, c servercfg.Config, dir string, log func(string), managed func(context.Context, servercfg.User, wire.Connect) (*net.TCPConn, bool, error), upstream ExitRoute) error {
	if err := c.Validate(); err != nil {
		return err
	}
	writers, err := serverTraces(dir, len(c.Users), c.DiagnosticsMode == "off")
	if err != nil {return err}
	for _, writer := range writers { defer writer.close() }
	// Remove only numeric runtime snapshots, including retired identities.
	old, err := filepath.Glob(filepath.Join(dir, "mailstream-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9].json"))
	if err != nil {return err}
	for _, name := range old {
		if err := removeTraceFile(name); err != nil {return err}
	}
	trace := writers[0]
	trace.event("server_start")
	if !servercfg.ValidProfileSize(len(c.Accounts)) || len(c.Accounts) > maxPlanAccounts {
		return servercfg.ErrConfig
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var authority *mailstream.DNSAuthority
	if c.DNS != nil {
		dnsStage := "authority_init"
		keys := map[string][]byte{}
		for _, u := range c.Users {
			if u.Enabled {
				key, e := hex.DecodeString(u.Key)
				if e != nil {
					return e
				}
				keys[u.ID] = key
			}
		}
		switch {
		case len(c.Accounts) > 0 && c.DNS.HybridData:
			// Account-bearing profile with hybrid DNS DATA enabled: a full,
			// data-capable authority in coexistence (hybrid) mode, not the
			// feedback-only authority. The grant it issues carries HybridData,
			// so the client attaches a data-capable carrier symmetrically.
			authority, err = mailstream.NewDNSAuthority(ctx, c.DNS.DNSConfig, keys, true)
		case len(c.Accounts) > 0:
			authority, err = mailstream.NewDNSFeedbackAuthority(ctx, c.DNS.DNSConfig, keys)
		default:
			authority, err = mailstream.NewDNSAuthority(ctx, c.DNS.DNSConfig, keys, false)
		}
		for _, key := range keys {
			clear(key)
		}
		if err == nil {
			dnsStage = "listener_bind"
			var stopDNS func()
			stopDNS, err = authority.Listen(ctx, c.DNS.Listen, func(e error) {
				code := dnsStartupFailureCode(e)
				_ = trace.record(map[string]any{"Event":"dns_listener_failure","Revision":TransportRevision,"SampledAtMS":time.Now().UnixMilli(),"Stage":"listener_runtime","Failure":code})
				if log != nil {
					log("event=dns_listener_failure reason="+code)
				}
			})
			if err == nil {
				defer stopDNS()
				defer authority.Close()
				trace.event("dns_listener_started")
				go func(a *mailstream.DNSAuthority) {
					ticker := time.NewTicker(time.Second)
					defer ticker.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case now := <-ticker.C:
							_ = trace.record(map[string]any{"Event": "dns_authority_snapshot", "Revision": TransportRevision, "SampledAtMS": now.UnixMilli(), "DNS": a.Stats()})
						}
					}
				}(authority)
			} else {
				authority.Close()
				authority = nil
			}
		}
		if err != nil {
			code := dnsStartupFailureCode(err)
			_ = trace.record(map[string]any{"Event":"dns_start_failure","Revision":TransportRevision,"SampledAtMS":time.Now().UnixMilli(),"Stage":dnsStage,"Failure":code})
			if log != nil {
				log("event=dns_start_failure stage="+dnsStage+" reason="+code)
			}
			if len(c.Accounts) == 0 {
				return err
			}
			if log != nil {
				log("event=dns_start_failure mail=available")
			}
		}
	}
	traffic := map[string]*trafficCounters{}
	for _, u := range c.Users {
		if u.Enabled {
			traffic[u.ID] = &trafficCounters{}
		}
	}
	stopTraffic, err := monitorTraffic(ctx, dir, c.Users, traffic)
	if err != nil {
		return err
	}
	defer stopTraffic()
	done := make(chan error, len(c.Users))
	limits := c.TransportForUsers()
	// Each identity reserves one standing control socket at each endpoint.
	// An admitted pair adds six sockets: DATA read and two APPEND owners each.
	// Before admission neither endpoint opens a writer, so a refused identity
	// stays within the configured provider budget while receiving BUSY.
	slots := limits.Participants
	if len(c.Accounts) > 0 {
		slots = min(limits.Participants, (limits.AccountSessions-2*limits.Participants)/6, (limits.EndpointConnections/len(c.Accounts)-limits.Participants)/3)
	}
	if slots < 1 {
		return errors.New("MAILSTREAM_SOCKET_BUDGET")
	}
	admission := &sessionAdmission{limit: slots, owners: map[string]int{}, grants: map[string][]string{}}
	for _, account := range c.Accounts {
		admission.accounts = append(admission.accounts, account.ID)
	}
	reclaimer := mailstream.NewReclamationCoordinator()
	active := 0
	for _, u := range c.Users {
		if !u.Enabled {
			continue
		}
		profileTrace := writers[active]
		active++
		p := servercfg.Profile{Settings: c.SettingsForClient(u.ID), DNS: c.DNSProfile(), Schema: 1, Kind: "itom-imap-probe", Server: c.Server, Provider: c.Provider, User: u, Accounts: c.Accounts, Transport: c.TransportForUsers()}
		if authority == nil {
			p.DNS = nil
		}
		go func() {
			var aux *mailstream.PacketLanes
			// Attach the data carrier for a DNS-only profile, or for an
			// account-bearing profile when hybrid DNS DATA is enabled. A
			// feedback-only authority returns no data carrier here.
			if authority != nil && (len(c.Accounts) == 0 || c.DNS.HybridData) {
				aux = authority.Carrier(u.ID)
			}
			done <- serveProfile(ctx, p, profileTrace, traffic[u.ID], admission, reclaimer, log, managed, upstream, aux, authority)
		}()
	}
	if active == 0 {
		return servercfg.ErrConfig
	}
	var result error
	for range active {
		if err := <-done; err != nil {
			cancel()
			result = errors.Join(result, err)
		}
	}
	return result
}
func serveProfile(ctx context.Context, p servercfg.Profile, trace *traceWriter, traffic *trafficCounters, admission *sessionAdmission, reclaimer *mailstream.ReclamationCoordinator, log func(string), managed func(context.Context, servercfg.User, wire.Connect) (*net.TCPConn, bool, error), upstream ExitRoute, aux *mailstream.PacketLanes, authorities ...*mailstream.DNSAuthority) (result error) {
	accounts, key, err := profileAccounts(p, &net.Dialer{Timeout: 15 * time.Second}, nil)
	if err != nil {
		return err
	}
	defer clear(key)
	var current atomic.Pointer[mailstream.Session]
	var feedback *mailstream.DNSAuthority
	if len(authorities)>0 {feedback=authorities[0]}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, mailstream.ErrProtocol
		}
		if strings.EqualFold(host,"rtt.exit.itom.invalid") {
			if network!="tcp" || port!="1" {return nil,mailstream.ErrProtocol}
			direct:=func(call context.Context,target string)(net.Conn,error){
				// Configured but unavailable egress must not masquerade as
				// a low direct RTT, even for an optional legacy route.
				if upstream!=nil && upstream.RouteMode()!="direct" {return nil,mailstream.ErrExitConnect}
				return relay.OpenRTTEcho(call,relay.RTTDirect),nil
			}
			if upstream==nil {return direct(ctx,relay.RTTTarget)}
			return upstream.Dial(ctx,relay.RTTTarget,direct)
		}
		if strings.EqualFold(host, pathHost) {
			if port == "2" && network == "tcp" && p.Settings.Valid() {
				return settingsPipe(ctx, p.Settings), nil
			}
			if port != "1" {
				return nil, mailstream.ErrProtocol
			}
			local, peer := net.Pipe()
			go func() {
				defer peer.Close()
				stop := context.AfterFunc(ctx, func() { peer.Close() })
				defer stop()
				_, _ = io.Copy(peer, peer)
			}()
			return local, nil
		}
		if managed != nil {
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil {
				return nil, mailstream.ErrProtocol
			}
			if conn, handled, err := managed(ctx, p.User, wire.Connect{Host: host, Port: uint16(n)}); handled {
				if err != nil || conn == nil {
					return nil, err
				}
				return traffic.wrap(conn), nil
			}
		}
		conn, err := dialUserExit(ctx, network, address, upstream)
		if err != nil {
			return nil, err
		}
		return traffic.wrap(conn), nil
	}
	if len(accounts) == 0 {
		if aux == nil {
			return servercfg.ErrConfig
		}
		link := &mailstream.AuxiliaryLink{Carrier: aux}
		return mailstream.ServeWithOptions(ctx, link, profileIdentity(p), key, dial, mailstream.ServerOptions{IdleTimeout: 30 * time.Second})
	}
	for i := range accounts {
		accounts[i].Reclamation = reclaimer
	}
	identity := profileIdentity(p)
	link, err := mailstream.NewStoredIMAPLink(ctx, identity, accounts, false, filepath.Dir(trace.path))
	if err != nil {
		return err
	}
	defer func() {
		closeErr := link.Close()
		result = errors.Join(result, closeErr)
		_ = trace.record(map[string]any{"Event": "server_link_closed", "Revision": TransportRevision, "User": p.User.ID, "StorageCleanup": "UNVERIFIED_RETENTION_PRESERVED", "Failure": failureCode(closeErr), "SampledAtMS": time.Now().UnixMilli()})
	}()
	// Hybrid coexistence: bind the data carrier so the mail session can receive
	// and send application DATA over DNS. Feedback-only profiles leave aux nil
	// and keep the RC26 behavior (no auxiliary bound to the mail session). The
	// link owns the carrier teardown via link.Close above.
	if aux != nil {
		if err := link.SetAuxiliary(aux); err != nil {
			return err
		}
	}
	monitor, stop := context.WithCancel(ctx)
	defer stop()
	if !trace.disabled {
		fieldDone := make(chan struct{})
		go func() {
			defer close(fieldDone)
			trace.fieldWindows(monitor, current.Load, true)
		}()
		defer func() { stop(); <-fieldDone }()
	}
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		var lastCleanup cleanupSummary
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-monitor.Done():
				return
			case <-ticker.C:
				var session any
				s := current.Load()
				if s != nil {
					session = s.Snapshot()
				}
				var mail mailstream.MailSnapshot
				if trace != nil && !trace.disabled && s != nil {
					mail = link.TraceSnapshot()
				} else {
					mail = link.Snapshot()
				}
				if s == nil && log != nil && !trace.disabled {
					lastCleanup.observe(mail, log)
				}
				if current.Load() != nil {
					if admission.observeStorage(p.User.ID, mail, time.Now()) && log != nil {
						log("event=storage_grant_replacement user=" + p.User.ID)
					}
				}
				mode := "direct"
				var exitCounts map[string]uint64
				if upstream != nil {
					mode = upstream.RouteMode()
					exitCounts = upstream.NegotiationCounts()
				}
				snapshot := map[string]any{"Event": "runtime", "Revision": TransportRevision, "User": p.User.ID, "Mail": mail, "Session": session, "EncryptedExit": mode != "direct", "ExitRouteMode": mode, "ExitNegotiation": exitCounts, "ExitUploadBytes": traffic.upload.Load(), "ExitDownloadBytes": traffic.download.Load(), "SampledAtMS": time.Now().UnixMilli()}
				_ = trace.sessionRecord(s, snapshot, true)
			}
		}
	}()
	defer func() { stop(); <-joined }()
	capacityDone := make(chan struct{})
	go func() {
		defer close(capacityDone)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var state capacityState
		for {
			select {
			case <-monitor.Done():
				return
			case now := <-ticker.C:
				if sess := current.Load(); sess != nil {
					d, changed := admission.capacityTick(p.User.ID, sess, link.Snapshot(), now, &state)
					priorMode := state.mode
					// The hybrid data carrier is not bound to the mail link (RC26
					// coexistence), so DNS health lives on the authority carrier.
					var dns mailstream.AuxiliaryStatus
					if aux != nil {
						dns = aux.Status()
					}
					mode := state.updateMode(now, mailstream.DeriveCarrierMode(d.Reason == "CONGESTED_FLOOR", dns))
					link.SetCarrierMode(mode)
					if changed || d.Reason != state.lastReason || mode != priorMode || state.peerSeq != 0 {
						state.lastReason = d.Reason
						_ = trace.sessionRecord(sess, map[string]any{"Event": "account_controller", "Revision": TransportRevision, "User": p.User.ID, "Reason": d.Reason, "TargetAccounts": d.Target, "CarrierMode": int(mode), "Local": state.local, "Peer": state.peer, "PeerSequence": state.peerSeq, "PeerAgeMS": state.peerAgeMS, "PeerReportValid": state.peerValid, "PeerEpoch": state.epoch, "BaselineAccounts": state.baseline, "EffectiveCeiling": state.ceiling, "EligibleSpareAccounts": state.spareCount, "SampledAtMS": now.UnixMilli()}, false)
					}
				}
			}
		}
	}()
	defer func() { stop(); <-capacityDone }()
	return mailstream.ServeWithOptions(ctx, link, identity, key, dial, mailstream.ServerOptions{DNS: p.DNS, AdaptiveAccounts: true, AdaptiveAccountLimit: EngineBuild.accountLimit(TransportRevision), Admit: func() (func(), error) {
		return admission.acquirePreferred(p.User.ID, initialGrantPreference(admission.accounts, link.Snapshot().Lines))
	}, AccountCeiling: func(ceiling int) { admission.setCeiling(p.User.ID, ceiling) }, AccountScope: func(ceiling int, ids []string) { admission.setScope(p.User.ID, ceiling, ids) }, Disconnected: func(s *mailstream.Session) {
		if feedback!=nil {feedback.UnbindFeedbackSession(p.User.ID,s)}
		s.DisableFieldTrace()
		if current.CompareAndSwap(s, nil) {
			if err := trace.changeSession(s, nil, ""); err != nil && log != nil {
				log("event=trace_reset_failed")
			}
		}
	}, HandshakeFailure: func(stage string, err error) {
		_ = trace.record(map[string]any{"Event": "session_start_failure", "Revision": TransportRevision, "User": p.User.ID, "Stage": stage, "Failure": failureCode(err), "Mail": link.Snapshot(), "SampledAtMS": time.Now().UnixMilli()})
	}, InitialAccountGrant: func() []string { return admission.grant(p.User.ID) }, LiveAccountGrant: func() []string { return admission.grant(p.User.ID) }, IdleTimeout: 30 * time.Second, Connected: func(s *mailstream.Session) {
		if err := trace.changeSession(nil, s, "mailstream-"+p.User.ID+".json"); err != nil && log != nil {
			log("event=trace_reset_failed")
		}
		if !trace.disabled {
			s.EnableFieldTrace()
		}
		current.Store(s)
		if feedback!=nil {feedback.BindFeedbackSession(p.User.ID,s)}
		_ = trace.sessionRecord(s, map[string]any{"Event": "session_ready", "Revision": TransportRevision, "User": p.User.ID, "Mail": link.Snapshot(), "SampledAtMS": time.Now().UnixMilli()}, false)
		if log != nil {
			log("event=mailstream_session state=ready user=" + p.User.ID)
		}
	}})
}

// Admission counts active identities, not configured profiles. Replacing your
// own authenticated session reserves the same slot until its readers join.
// At the default ten sockets/account, two profiles can wait but only one may
// add its DATA pair. A refused second user gets an encrypted BUSY response.
type sessionAdmission struct {
	mu       sync.Mutex
	limit    int
	owners   map[string]int
	accounts []string
	grants   map[string][]string
	ceilings map[string]int
	scopes   map[string][]string
	order    []string
	storage  map[string]*storageGrantWatch
}

// Prefer usable storage headroom, not raw account IDs or lowest instantaneous
// RTT. The existing admission-order planner still controls exact grant sizes
// and exclusivity. Do not evict accounts from already admitted users merely
// because an instantaneous sample changes.
func preferredGrantAccounts(lines []mailstream.MailAccountSnapshot) []string {
	lines = append([]mailstream.MailAccountSnapshot(nil), lines...)
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if (a.Failure != "") != (b.Failure != "") {
			return a.Failure == ""
		}
		// Prefer a usable standing reader over small differences in storage headroom.
		usable := func(x mailstream.MailAccountSnapshot) bool {
			return x.Ready && !x.BulkBlocked && x.BulkHeadroomBytes >= storageGrantMinimumHeadroom
		}
		if usable(a) != usable(b) {
			return usable(a)
		}
		if a.BulkHeadroomBytes != b.BulkHeadroomBytes {
			return a.BulkHeadroomBytes > b.BulkHeadroomBytes
		}
		if a.StoragePressure != b.StoragePressure {
			return !a.StoragePressure
		}
		if a.Ready != b.Ready {
			return a.Ready
		}
		return a.Account < b.Account
	})
	ids := make([]string, 0, len(lines))
	for _, line := range lines {
		ids = append(ids, line.Account)
	}
	return ids
}

func (a *sessionAdmission) acquire(identity string) (func(), error) {
	return a.acquirePreferred(identity, nil)
}

func (a *sessionAdmission) acquirePreferred(identity string, preferred []string) (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.accounts) < 2 || len(a.accounts)>maxPlanAccounts || (a.owners[identity] == 0 && len(a.owners) >= min(a.limit,maxPlanUsers)) {
		return nil, mailstream.ErrBusy
	}
	if a.owners[identity] == 0 {
		a.order = append(a.order, identity)
		if a.grants == nil {
			a.grants = make(map[string][]string)
		}
		// Rebalance treats previous entries as ordered preferences and validates
		// each against the configured pool. Existing users are processed first.
		a.grants[identity] = append([]string(nil), preferred...)
		a.controllerBaselines()
	}
	a.owners[identity]++
	var once sync.Once
	return func() {
		once.Do(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.owners[identity]--
			if a.owners[identity] == 0 {
				delete(a.owners, identity)
				delete(a.storage, identity)
				delete(a.ceilings, identity)
				delete(a.scopes, identity)
				for i, u := range a.order {
					if u == identity {
						a.order = append(a.order[:i], a.order[i+1:]...)
						break
					}
				}
				a.controllerBaselines()
			}
		})
	}, nil
}

// setCeiling runs only after the previous session detached, while the new admission is owned.
func (a *sessionAdmission) setCeiling(identity string, ceiling int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.owners[identity] == 0 {
		return
	}
	if a.ceilings == nil {
		a.ceilings = map[string]int{}
	}
	if ceiling == 0 {
		delete(a.ceilings, identity)
	} else {
		a.ceilings[identity] = ceiling
	}
	a.controllerBaselines()
}

func (a *sessionAdmission) setScope(identity string, ceiling int, ids []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.owners[identity] == 0 {
		return
	}
	if a.scopes == nil {
		a.scopes = map[string][]string{}
	}
	if a.ceilings == nil {
		a.ceilings = map[string]int{}
	}
	a.scopes[identity] = append([]string(nil), ids...)
	a.ceilings[identity] = ceiling
	a.controllerBaselines()
}
func (a *sessionAdmission) eligible(identity, account string) bool {
	ids, restricted := a.scopes[identity]
	return !restricted || slices.Contains(ids, account)
}

func (a *sessionAdmission) grant(identity string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.grants[identity]...)
}

const TrafficFile = "traffic.json"

// These count useful bytes at the real server exit. Private readiness echo,
// retransmissions, mailbox headers and receipts are excluded.
type trafficCounters struct {
	upload, download atomic.Uint64
	sockets          atomic.Int64
}
type countedExit struct {
	net.Conn
	counters *trafficCounters
	once     sync.Once
}

func (t *trafficCounters) wrap(conn net.Conn) net.Conn {
	t.sockets.Add(1)
	return &countedExit{Conn: conn, counters: t}
}
func (c *countedExit) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.counters.download.Add(uint64(n))
	return n, err
}
func (c *countedExit) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.counters.upload.Add(uint64(n))
	return n, err
}
func (c *countedExit) CloseWrite() error {
	if conn, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return conn.CloseWrite()
	}
	return errors.New("MAILSTREAM_HALF_CLOSE_UNAVAILABLE")
}
func (c *countedExit) Close() error {
	c.once.Do(func() { c.counters.sockets.Add(-1) })
	return c.Conn.Close()
}

func monitorTraffic(parent context.Context, dir string, users []servercfg.User, counters map[string]*trafficCounters) (func(), error) {
	ctx, cancel := context.WithCancel(parent)
	started := time.Now()
	write := func(running bool) error {
		snapshot := TrafficSnapshot{Instance: strconv.FormatInt(started.UnixNano(), 36), StartedAtMS: started.UnixMilli(), SampledAtMS: time.Now().UnixMilli(), Running: running}
		for _, user := range users {
			if t := counters[user.ID]; t != nil {
				snapshot.Users = append(snapshot.Users, UserTraffic{user.ID, t.upload.Load(), t.download.Load(), t.sockets.Load()})
			}
		}
		return writePrivate(filepath.Join(dir, TrafficFile), snapshot)
	}
	if err := write(true); err != nil {
		cancel()
		return nil, err
	}
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		defer write(false)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = write(true)
			}
		}
	}()
	return func() { cancel(); <-joined }, nil
}

type UserTraffic struct {
	ID       string `json:"uid"`
	Upload   uint64 `json:"upload_bytes"`
	Download uint64 `json:"download_bytes"`
	Sockets  int64  `json:"tcp_sockets"`
}
type TrafficSnapshot struct {
	Instance    string        `json:"instance"`
	StartedAtMS int64         `json:"started_at_ms"`
	SampledAtMS int64         `json:"sampled_at_ms"`
	Running     bool          `json:"running"`
	Users       []UserTraffic `json:"users"`
}

func ReadTraffic(path string) (TrafficSnapshot, error) {
	var result TrafficSnapshot
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &result)
	}
	return result, err
}
func writePrivate(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".mailstream-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(raw); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}


// Classify startup errors without writing credentials, raw configuration,
// resolver addresses, or arbitrary wrapped error messages into the trace.
func dnsStartupFailureCode(err error) string {
	switch {
	case errors.Is(err,syscall.EADDRINUSE): return "ADDRESS_IN_USE"
	case errors.Is(err,syscall.EADDRNOTAVAIL): return "ADDRESS_NOT_AVAILABLE"
	case errors.Is(err,syscall.EACCES),errors.Is(err,syscall.EPERM): return "PERMISSION_DENIED"
	case errors.Is(err,context.Canceled): return "CANCELLED"
	case errors.Is(err,mailstream.ErrProtocol): return "INVALID_CONFIGURATION"
	default: return "DNS_INITIALIZATION_FAILED"
	}
}
