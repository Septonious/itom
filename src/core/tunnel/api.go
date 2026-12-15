// Package tunnel is the Android/manager boundary for the new mailbox stream
// runtime. The retired session-v2 implementation is outside the source module;
// there is no selectable legacy data path or wallet/grant startup dependency.
package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"itom.local/core/mailbox"
	"itom.local/core/netroute"
	"itom.local/core/servercfg"
	"itom.local/core/socks"
	"itom.local/core/wire"
	mailstream "itom.local/mailstream"
)

const TransportRevision = "itom-2-0-rc19"
const pathHost = "path.mailstream.itom.invalid"

type Dial = mailstream.NetworkDialer

func NetworkDial(d mailbox.NetworkDialer) Dial { return d }

type Stats struct {
	ActiveLines, TotalLines, TCP int
	RTTMillis                    int64
}
type ClientOptions struct {
	mailProviderTest bool
	Distribution Distribution
	DNSProtector interface{ Protect(int) bool }
	// FrontendDiagnostics supplies only cumulative, credential-free native counters.
	FrontendDiagnostics func() any
	Diagnostics         bool
	SampleAccountRTT    bool
	TLSConfig           *tls.Config
	Progress            func(StartupProgress)
}
type StartupProgress struct {
	Stage, ConfigHash, FailureReason string
	RequestKeywordBytes              int
	SelectedLines, TotalLines        int
}
type ClientSnapshot struct {
	Settings *servercfg.ClientSettings `json:"-"`
	SettingsSynced bool
	Application mailstream.ApplicationProgress
	ControlOutstanding int
	DNS mailstream.AuxiliaryStatus `json:"DNS"`
	IngressProbe ProbeSnapshot
	ExitProbe ExitProbeSnapshot
	Echo30s EchoWindow
	Stats
	ServerMessage            string
	ServerMessageRevision    uint64
	SampledAtMS              int64
	Lines                    []LineDiagnostic
	Events                   []string
	TransportStreams         int
	ConfiguredAccounts       int
	MaximumAllocatedAccounts int
	NetworkType              string
	AllocatedAccounts        int
	AssignedSocketCapacity   int
	TargetSocketCapacity     int
	UsableAccounts           int
	MinimumAccountsDegraded  bool
	GrantNegotiated          bool
}
type LineDiagnostic struct {
	Account, Stage, ReadinessReason string
	AccountID                       string
	Ready                           bool
	ActiveLines, TotalLines         int
	RTTMillis, IMAPLatencyMillis    int64
	RTTFresh, IMAPLatencyFresh      bool
	PathRTT AccountPathRTT
	UploadBytes, DownloadBytes      uint64
	TCPStreams                      int
	UpBps, DownBps                  uint64
	RateReady                       bool
	ControlMessageReservations      uint64
	ControlMessageLimit             int
	ControlBackpressure             bool
}
type ProbeSnapshot struct {
	Samples, Failures      uint64
	RTTMillis, SampledAtMS int64
	Failure                string
}
type Client struct {
	settings *servercfg.ClientSettings
	session     *mailstream.Session
	link        *mailstream.IMAPLink
	dnsOnly     *mailstream.DNSCarrier
	dnsMonitor *mailstream.DNSProbeMonitor
	profile     servercfg.Profile
	cancel      context.CancelFunc
	workers     sync.WaitGroup
	mu          sync.Mutex
	probe       ProbeSnapshot
	exitProbe ExitProbeSnapshot
	echo echoHistory
	latestPathToken uint64
	accountPathRTT map[string]*accountRTTHistory
	pathCapture *pathProbeCapture
	events      []string
	trace       *traceWriter
	traceProbes bool
	rates       map[string]accountRate
	snapshotMu  sync.Mutex
	closeOnce   sync.Once
	closeErr    error
	networkType string
}

func profileIdentity(p servercfg.Profile) string {
	b := append(append([]byte("ITOM-mailstream-profile-recovery-v1\x00"), p.Server[:]...), []byte("\x00"+p.User.ID)...)
	digest := sha256.Sum256(b)
	return hex.EncodeToString(digest[:16])
}

// Metadata-only fingerprint for matching startup evidence. Passwords, TLS
// internals and per-session secrets never enter diagnostics or this digest.
func profileConfigHash(p servercfg.Profile) string {
	type account struct {
		ID, Host, Username string
		Port               int
	}
	value := struct {
		Identity                 string
		Accounts                 []account
		MaximumAllocatedAccounts int `json:",omitempty"`
	}{Identity: profileIdentity(p), MaximumAllocatedAccounts: p.MaximumAllocatedAccounts}
	for _, a := range p.Accounts {
		value.Accounts = append(value.Accounts, account{a.ID, a.Mail.Host, a.Mail.Username, a.Mail.Port})
	}
	raw, _ := json.Marshal(value)
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
func profileAccounts(p servercfg.Profile, d Dial, roots *tls.Config) ([]mailstream.MailAccount, []byte, error) {
	if p.Schema != 1 || p.Kind != "itom-imap-probe" || !p.User.Enabled || !servercfg.ValidProfileSize(len(p.Accounts)) || len(p.Accounts) > maxPlanAccounts {
		return nil, nil, servercfg.ErrConfig
	}
	if err := (servercfg.Config{Schema: 1, Server: p.Server, Provider: p.Provider, Users: []servercfg.User{p.User}, Accounts: p.Accounts, Transport: p.Transport}).Validate(); err != nil {
		return nil, nil, err
	}
	if p.MaximumAllocatedAccounts < 0 || p.MaximumAllocatedAccounts > len(p.Accounts) || p.MaximumAllocatedAccounts != 0 && p.MaximumAllocatedAccounts < 2 {
		return nil, nil, servercfg.ErrConfig
	}
	if p.DNS != nil && p.DNS.Validate() != nil {
		return nil, nil, servercfg.ErrConfig
	}
	limits := p.Transport.Effective()
	// Each peer bootstraps on one control socket. An admitted pair adds
	// six sockets, giving four real lines per account at each endpoint.
	if len(p.Accounts) > 0 && (limits.AccountSessions < 2*limits.Participants+6 || limits.EndpointConnections < (limits.Participants+3)*len(p.Accounts)) {
		return nil, nil, errors.New("MAILSTREAM_SOCKET_BUDGET")
	}
	if roots != nil && roots.InsecureSkipVerify {
		return nil, nil, mailstream.ErrAuth
	}
	key, err := hex.DecodeString(p.User.Key)
	if err != nil || len(key) != 32 {
		return nil, nil, servercfg.ErrConfig
	}
	var accounts []mailstream.MailAccount
	pools := make(map[string]*netroute.MailPool)
	for _, a := range p.Accounts {
		if a.Mail.TLS != "tls" {
			clear(key)
			return nil, nil, errors.New("MAILSTREAM_TLS_REQUIRED")
		}
		account := mailstream.MailAccount{ServerCreatesControls: true, ID: a.ID, Host: a.Mail.Host, DialIP: a.Mail.DialIP, Port: a.Mail.Port, Username: a.Mail.Username, Password: a.Mail.Password, Dialer: d}
		if account.DialIP == "" && net.ParseIP(account.Host) == nil {
			host := net.JoinHostPort(account.Host, strconv.Itoa(account.Port))
			if pools[host] == nil {
				pools[host] = new(netroute.MailPool)
			}
			account.Dialer = pools[host].ForAccount(d, len(accounts))
		}
		if roots != nil {
			account.Roots = roots.RootCAs
		}
		accounts = append(accounts, account)
	}
	return accounts, key, nil
}

func StartClient(ctx context.Context, p servercfg.Profile, dir string, d Dial) (*Client, error) {
	return StartClientWithOptions(ctx, p, dir, d, ClientOptions{})
}
func StartClientWithOptions(ctx context.Context, p servercfg.Profile, dir string, d Dial, o ClientOptions) (*Client,error) {
	client,err:=startClientAttempt(ctx,p,dir,d,o)
	if err==nil || !retryPeerVerification(ctx,err) {return client,err}
	// The first attempt has fully unwound its sockets and persisted ledger.
	// Retry one transient closure with a fresh authenticated session only.
	timer:=time.NewTimer(750*time.Millisecond)
	defer timer.Stop()
	select {case <-ctx.Done():return nil,ctx.Err();case <-timer.C:}
	// The retry starts a new trace after the failed attempt has retired.
	return startClientAttempt(ctx,p,dir,d,o)
}

func retryPeerVerification(ctx context.Context,err error) bool {
	var startup *startupError
	return ctx.Err()==nil && errors.As(err,&startup) && startup.stage=="PEER_VERIFY" && errors.Is(startup.cause,mailstream.ErrClosed) && !errors.Is(startup.cause,mailstream.ErrAuth) && !errors.Is(startup.cause,mailstream.ErrProtocol) && !errors.Is(startup.cause,mailstream.ErrStorage)
}

func startClientAttempt(ctx context.Context, p servercfg.Profile, dir string, d Dial, o ClientOptions) (client *Client, err error) {
	var trace *traceWriter
	if o.mailProviderTest {
		// Use the normal retention ledger without replacing its existing traces.
		trace = &traceWriter{disabled: true, closed: true}
	} else {
		trace, err = newTrace(dir)
		if err != nil {
			return nil, err
		}
		trace.disabled = !o.Diagnostics
	}
	stage := "PROFILE"
	identity := profileIdentity(p)
	configHash := profileConfigHash(p)
	var progressMu sync.Mutex
	var observedSession *mailstream.Session
	report := func(failure string, link *mailstream.IMAPLink) {
		progressMu.Lock()
		defer progressMu.Unlock()
		n := 0
		if link != nil {
			snap := link.Snapshot()
			n = snap.Ready + snap.Writers + snap.ControlWriters + snap.Data
		}
		progress := StartupProgress{Stage: stage, ConfigHash: configHash, FailureReason: failure, SelectedLines: n, TotalLines: mailstream.ConnectionsPerAccount * o.Distribution.requestedAccounts(len(p.Accounts), p.MaximumAllocatedAccounts)}
		record := map[string]any{"Event": "startup", "Revision": TransportRevision, "Progress": progress, "SampledAtMS": time.Now().UnixMilli()}
		if link != nil {
			record["Mail"] = link.Snapshot()
		}
		if observedSession != nil {
			record["Session"] = observedSession.Snapshot()
		}
		if failure != "" && link != nil {
			record["Events"] = link.Events()
		}
		_ = trace.record(record)
		if o.Progress != nil {
			o.Progress(progress)
		}
	}
	report("", nil)
	defer func() {
		if err != nil {
			report(failureCode(err), nil)
			_ = trace.close()
			err = &startupError{stage, err}
		}
	}()
	accounts, key, err := profileAccounts(p, d, o.TLSConfig)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	life, cancel := context.WithCancel(ctx)
	if len(accounts) == 0 {
		if o.mailProviderTest {
			cancel()
			return nil, servercfg.ErrConfig
		}
		stage = "DNS"
		report("", nil)
		return startDNSOnly(life, cancel, p, key, identity, trace, o)
	}
	stage = "STORAGE"
	report("", nil)
	link, err := mailstream.NewStagedStoredIMAPLink(life, identity, accounts, dir)
	if err != nil {
		cancel()
		return nil, err
	}
	owned := false
	defer func() {
		if !owned {
			cancel()
			if closeErr:=link.Close();closeErr!=nil {err=errors.Join(err,mailstream.ErrStorage,closeErr)}
		}
	}()
	startup, stop := context.WithTimeout(life, 45*time.Second)
	defer stop()
	stage = "NOISE"
	report("", link)
	status, stopStatus := context.WithCancel(startup)
	statusDone := make(chan struct{})
	go func() {
		defer close(statusDone)
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-status.Done():
				return
			case <-tick.C:
				report("", link)
			}
		}
	}()
	defer func() { stopStatus(); <-statusDone }()
	// Capture only the authenticated server grant during the IMAP handshake.
	// No DNS socket, goroutine, publication queue or startup wait is allowed
	// until the entire primary data path has been verified.
	var dnsGrantMu sync.Mutex
	var dnsGrant *mailstream.DNSConfig
	link.SetDNSStartup(func(_ context.Context, cfg *mailstream.DNSConfig) {
		dnsGrantMu.Lock()
		defer dnsGrantMu.Unlock()
		dnsGrant = nil
		if cfg != nil {
			copy := *cfg
			copy.Resolvers = append([]string(nil), cfg.Resolvers...)
			dnsGrant = &copy
		}
	})
	session, err := mailstream.ConnectAdaptiveWithProgress(startup, link, identity, key, o.Distribution.requestedAccounts(len(accounts), p.MaximumAllocatedAccounts), func(next string) {
		progressMu.Lock()
		stage = next
		progressMu.Unlock()
		report("", link)
	})
	if err != nil {
		if link.Snapshot().Ready == 0 && stage == "CONTROL_BOOTSTRAP" {
			progressMu.Lock()
			stage = "IMAP"
			progressMu.Unlock()
		}
		report(failureCode(err), link)
		return nil, err
	}
	client = &Client{session: session, link: link, profile: p, cancel: cancel, trace: trace, traceProbes: o.Diagnostics}
	progressMu.Lock()
	observedSession = session
	stage = "PATH"
	progressMu.Unlock()
	defer func() {
		if !owned && err != nil {
			report(failureCode(err), link)
		}
	}()
	report("", link)
	if err = verifyDataPath(startup, session); err != nil {
		session.Close()
		return nil, err
	}
	progressMu.Lock()
	stage = "READY"
	progressMu.Unlock()
	report("", link)
	if o.mailProviderTest {
		// The caller owns a single synthetic stream test session. Leave out
		// DNS attachment, exit probes, settings refresh and trace workers.
		owned = true
		return client, nil
	}
	dnsGrantMu.Lock()
	grant := dnsGrant
	dnsGrantMu.Unlock()
	if grant != nil && grant.HybridData {
		// Hybrid DNS DATA: attach a data-capable carrier to the mail link. Its
		// receive stream joins the one authenticated dispatch, and the existing
		// sendHybrid policy routes eligible frames (OPEN, bounded fast prefixes,
		// feedback) across DNS and mail. Attach is non-blocking: DNS readiness
		// never gates the verified mail primary, and sendHybrid falls back to
		// mail until the carrier reports ready. The link owns the carrier and
		// closes it (closeAuxiliary) on teardown.
		carrier, e := mailstream.NewDNSCarrier(life, *grant, p.User.ID, key, o.DNSProtector, true)
		if e == nil {
			if e = link.SetAuxiliary(carrier); e == nil {
				trace.event("dns_hybrid_carrier_started")
			} else {
				carrier.Close()
				trace.event("dns_hybrid_carrier_attach_failure")
			}
		} else {
			trace.event("dns_hybrid_carrier_start_failure")
		}
	} else if grant != nil {
		monitor, e := mailstream.NewDNSFeedbackMonitor(life, *grant, p.User.ID, key, o.DNSProtector,session)
		if e == nil {
			client.dnsMonitor = monitor
			trace.event("dns_feedback_started")
		} else {
			trace.event("dns_feedback_start_failure")
		}
	}
	recordRuntime := func() {
		if !o.Diagnostics {
			return
		}
		event := map[string]any{"Event": "client_runtime", "Revision": TransportRevision, "Client": client.Snapshot(), "Session": session.Snapshot(), "Mail": link.TraceSnapshot(), "SampledAtMS": time.Now().UnixMilli()}
		if o.FrontendDiagnostics != nil {
			event["Native"] = o.FrontendDiagnostics()
		}
		_ = trace.record(event)
	}
	recordRuntime()
	if o.Diagnostics {
		session.EnableFieldTrace()
		client.workers.Go(func() {
			defer session.DisableFieldTrace()
			trace.fieldWindows(life, func() *mailstream.Session { return session }, false)
		})
	}
	owned = true
	client.workers.Add(1)
	go client.accountController(life)
	client.workers.Go(func(){client.runMailPathProbes(life)})
	client.workers.Go(func() { client.refreshSettings(life) })
	client.workers.Add(1)
	go func() {
		defer client.workers.Done()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		var nextIngress time.Time
		// Integrity echo is mandatory; the diagnostic RTT is not an extra startup gate.
		first, done := context.WithTimeout(life, 5*time.Second)
		_, _ = client.samplePing(first)
		done()
		nextIngress=time.Now().Add(ingressProbeTick)
		for {
			select {
			case <-life.Done():
				session.Close()
				return
			case <-session.Done():
				cancel()
				return
			case <-ticker.C:
				if !time.Now().Before(nextIngress) {
					probe, done := context.WithTimeout(life, 5*time.Second)
					_, _ = client.samplePing(probe)
					done()
					nextIngress=time.Now().Add(ingressProbeTick)
				}
				if o.Diagnostics {
					recordRuntime()
				}
			}
		}
	}()
	return client, nil
}

func verifyDataPath(ctx context.Context, session *mailstream.Session) error {
	conn, err := session.OpenTCP(ctx, net.JoinHostPort(pathHost, "1"))
	if err != nil {
		return err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	probe := make([]byte, 16<<10)
	if _, err = rand.Read(probe); err != nil {
		return err
	}
	defer clear(probe)
	if _, err = io.Copy(conn, bytes.NewReader(probe)); err != nil {
		return err
	}
	echo := make([]byte, len(probe))
	defer clear(echo)
	if _, err = io.ReadFull(conn, echo); err != nil {
		return err
	}
	if !bytes.Equal(probe, echo) {
		return mailstream.ErrProtocol
	}
	return nil
}

type startupError struct {
	stage string
	cause error
}

func (e *startupError) Error() string {
	if errors.Is(e.cause, mailstream.ErrBusy) {
		return "MAILSTREAM_SERVER_BUSY"
	}
	return "MAILSTREAM_STARTUP_" + e.stage
}
func (e *startupError) Unwrap() error { return e.cause }
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.closeOnce.Do(func() {
		c.cancel()
		if c.dnsMonitor != nil {
			c.dnsMonitor.Close()
		}
		sessionErr := c.session.Close()
		var linkErr error
		if c.link != nil {
			linkErr = c.link.Close()
		} else if c.dnsOnly != nil {
			linkErr = c.dnsOnly.Close()
		}
		c.workers.Wait()
		c.closeErr = errors.Join(sessionErr, linkErr)
		// Diagnostic cleanup never modifies the durable retention ledger.
		if c.trace != nil {
			_ = c.trace.close()
		}
	})
	return c.closeErr
}
func (c *Client) samplePing(ctx context.Context) (time.Duration, error) {
	started := time.Now()
	d, err := c.session.Ping(ctx)
	ended := time.Now()
	c.mu.Lock()
	c.probe.SampledAtMS = ended.UnixMilli()
	if err != nil {
		c.probe.Failures++
		c.probe.Failure = failureCode(err)
	} else {
		c.probe.Samples++
		c.probe.RTTMillis = d.Milliseconds()
		c.probe.Failure = ""
	}
	c.mu.Unlock()
	if c.traceProbes && c.trace != nil {
		carrier := "imap"
		if c.dnsMonitor!=nil {carrier="imap_with_dns_feedback"}
		if c.link == nil {
			carrier = "dns"
		}
		_ = c.trace.record(map[string]any{"Event": "client_application_probe", "Revision": TransportRevision, "ProbeScope": "ingress_adaptive_echo", "ProbeCarrier": carrier, "StartedAtUS": started.UnixMicro(), "SampledAtMS": ended.UnixMilli(), "ElapsedUS": ended.Sub(started).Microseconds(), "RTTUS": d.Microseconds(), "Failure": failureCode(err)})
	}
	return d, err
}
func (c *Client) Ping(ctx context.Context) (time.Duration, error) { return c.samplePing(ctx) }
func (c *Client) Probe() ProbeSnapshot                            { c.mu.Lock(); defer c.mu.Unlock(); return c.probe }
func (c *Client) Stats() Stats                                    { return c.Snapshot().Stats }
// Cheap UI update: no account, resolver, storage or JSON snapshot.
func (c *Client) LiveRTT() int64 {c.mu.Lock();defer c.mu.Unlock();return c.exitRTTLocked(time.Now())}
func (c *Client) Failure() string {
	if err:=c.session.Err();err!=nil {
		return "MAILSTREAM_STOPPED_"+failureCode(err)
	}
	return ""
}
func (c *Client) Snapshot() ClientSnapshot {
	c.snapshotMu.Lock()
	defer c.snapshotMu.Unlock()
	if c.link == nil {
		s := ClientSnapshot{Stats: Stats{TCP: len(c.session.ActiveStreams())}, SampledAtMS: time.Now().UnixMilli(), DNS: mailstream.AuxiliaryStatus{State: "off"}}
		if c.dnsOnly != nil {
			s.DNS = c.dnsOnly.Status()
		}
		c.mu.Lock()
		s.RTTMillis = c.exitRTTLocked(time.Now())
	s.IngressProbe=c.probe
	s.ExitProbe=c.exitProbe
		s.NetworkType = c.networkType
		c.mu.Unlock()
		return s
	}
	mail := c.link.Snapshot()
	streams := c.session.ActiveStreams()
	capacity := mailstream.ConnectionsPerAccount * mail.AllocatedAccounts
	s := ClientSnapshot{DNS: c.link.AuxiliaryStatus(), Stats: Stats{TotalLines: capacity, TCP: len(streams)}, TransportStreams: len(streams), SampledAtMS: time.Now().UnixMilli(), ConfiguredAccounts: len(c.profile.Accounts), MaximumAllocatedAccounts: c.session.NegotiatedAccountCeiling(), AllocatedAccounts: mail.AllocatedAccounts, AssignedSocketCapacity: capacity, GrantNegotiated: mail.GrantNegotiated}
	if c.dnsMonitor != nil {
		s.DNS = c.dnsMonitor.Status()
	}
	c.mu.Lock()
	if c.settings != nil {
		settings := *c.settings
		s.Settings, s.SettingsSynced = &settings, true
	}
	c.mu.Unlock()
	s.Application = c.session.ApplicationProgress()
	for _, line := range mail.Lines {
		s.ControlOutstanding += max(0, line.ControlOutstanding)
		account := line.Account
		for _, a := range c.profile.Accounts {
			if a.ID == account {
				account = a.Mail.Username
				break
			}
		}
		active := 0
		if line.Ready {
			active++
		}
		if line.Writer {
			active++
		}
		if line.ControlWriter {
			active++
		}
		if line.Data {
			active++
		}
		s.ActiveLines += active
		if line.Allocated && line.PeerVerified && !line.PeerUnavailable && active == mailstream.ConnectionsPerAccount {
			s.UsableAccounts++
		}
		lineCapacity := 0
		if line.Allocated {
			lineCapacity = mailstream.ConnectionsPerAccount
		}
		s.Lines = append(s.Lines, LineDiagnostic{Account: account, AccountID: line.Account, Stage: line.Stage, ReadinessReason: line.Failure, Ready: active == mailstream.ConnectionsPerAccount, ActiveLines: active, TotalLines: lineCapacity,
			RTTMillis: line.RTTMillis, RTTFresh: line.RTTFresh, IMAPLatencyMillis: line.IMAPLatencyMillis, IMAPLatencyFresh: line.IMAPLatencyFresh,
			UploadBytes: line.UploadBytes, DownloadBytes: line.DownloadBytes, TCPStreams: c.link.AccountStreams(line.Account, streams), ControlMessageReservations: line.ControlMessageReservations, ControlMessageLimit: line.ControlMessageLimit, ControlBackpressure: line.ControlBackpressure})
	}
	s.TotalLines = max(s.TotalLines, s.ActiveLines) // physical prepare union may temporarily exceed committed capacity
	s.MinimumAccountsDegraded = s.GrantNegotiated && s.UsableAccounts < 2
	s.TargetSocketCapacity = c.session.TargetActiveAccounts(s.AllocatedAccounts) * mailstream.ConnectionsPerAccount
	c.mu.Lock()
	now:=time.Now()
	s.Echo30s = c.echo.snapshot(now)
	c.sampleAccountRates(s.Lines, now)
	for i:=range s.Lines {
		line:=&s.Lines[i]
		if line.TotalLines>0 && line.Ready {
			if h:=c.accountPathRTT[line.AccountID];h!=nil {line.PathRTT=h.snapshot(now)}
		} else {delete(c.accountPathRTT,line.AccountID)}
	}
	s.RTTMillis = c.exitRTTLocked(time.Now())
	s.IngressProbe=c.probe
	s.ExitProbe=c.exitProbe
	s.NetworkType = c.networkType
	if s.MaximumAllocatedAccounts == 0 {
		s.MaximumAllocatedAccounts = s.ConfiguredAccounts
	}
	s.Events = append([]string(nil), c.events...)
	c.mu.Unlock()
	return s
}
func (c *Client) Diagnostics() string {
	data := map[string]any{"Revision": TransportRevision, "Client": c.Snapshot(), "Session": c.session.Snapshot(), "Probe": c.Probe()}
	if c.link != nil {
		data["Mail"] = c.link.Snapshot()
		data["Events"] = c.link.Events()
	}
	raw, _ := json.Marshal(data)
	return string(raw)
}
func (c *Client) RecordNetworkEvent(code string, _ int64) {
	if len(code) == 0 || len(code) > 64 {
		return
	}
	for _, r := range code {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.events) == 64 {
		copy(c.events, c.events[1:])
		c.events = c.events[:63]
	}
	c.events = append(c.events, code)
}
func (c *Client) RecordApplicationCopyEvent(_ uint64, code string, _ int64, _ error, _ string) {
	c.RecordNetworkEvent(code, 0)
}
func (c *Client) Open(ctx context.Context, target wire.Connect) (socks.Stream, netip.AddrPort, error) {
	conn, err := c.session.OpenTCP(ctx, net.JoinHostPort(target.Host, strconv.Itoa(int(target.Port))))
	if err != nil {
		return nil, netip.AddrPort{}, err
	}
	stream, ok := conn.(socks.Stream)
	if !ok {
		conn.Close()
		return nil, netip.AddrPort{}, mailstream.ErrProtocol
	}
	return stream, netip.AddrPort{}, nil
}



func (c *Client) PingAccount(ctx context.Context, account string) (time.Duration, error) {
	return c.session.PingAccount(ctx, account)
}
