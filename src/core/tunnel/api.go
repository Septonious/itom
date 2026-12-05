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
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"itom.local/core/accountpolicy"
	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
	"itom.local/core/socks"
	"itom.local/core/wire"
	mailstream "itom.local/mailstream"
	"itom.local/mailstream/v160"
)

const TransportRevision = "itom-1-7-0-rc3"

var ErrInsufficientAccounts = errors.New("MAILSTREAM_MINIMUM_THREE_ACCOUNTS")

// Startup checks the authenticated local ingress echo, not the foreign exit.
const pathHost = "path.mailstream.itom.invalid"

type Dial = mailstream.NetworkDialer

func NetworkDial(d mailbox.NetworkDialer) Dial { return d }

type Stats struct {
	ActiveLines, TotalLines, TCP int
	RTTMillis                    int64
}
type ClientOptions struct {
	// Reconnect avoids bootstrap mailboxes still reserved by a preceding session.
	PreviousAccounts []string
	// FrontendDiagnostics supplies only cumulative, credential-free native counters.
	FrontendDiagnostics func() any
	Diagnostics         bool
	// SampleAccountRTT enables the live diagnostics sweep. Qualification uses its own schedule.
	SampleAccountRTT bool
	TLSConfig        *tls.Config
	Progress         func(StartupProgress)
}
type StartupProgress struct {
	Stage, ConfigHash, FailureReason string
	RequestKeywordBytes              int
	SelectedLines, TotalLines        int
}
type ClientSnapshot struct {
	Stats
	ServerMessage           string
	ServerMessageRevision   uint64
	SampledAtMS             int64
	Lines                   []LineDiagnostic
	Events                  []string
	TransportStreams        int
	ConfiguredAccounts      int
	AllocatedAccounts       int
	UsableAccounts          int
	MinimumAccountsDegraded bool
	AssignedSocketCapacity  int
	TargetSocketCapacity    int
	GrantNegotiated         bool
}
type LineDiagnostic struct {
	Account, Stage, ReadinessReason string
	AccountID                       string
	Ready                           bool
	ActiveLines, TotalLines         int
	RTTMillis, IMAPLatencyMillis    int64
	RTTFresh, IMAPLatencyFresh      bool
	UploadBytes, DownloadBytes      uint64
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
	session     *mailstream.Session
	link        *mailstream.CompactConnection
	registry    *v160.Registry
	profile     servercfg.Profile
	cancel      context.CancelFunc
	workers     sync.WaitGroup
	mu          sync.Mutex
	probe       ProbeSnapshot
	events      []string
	trace       *traceWriter
	rates       map[string]accountRate
	snapshotMu  sync.Mutex
	closeOnce   sync.Once
	networkType string
	diagnostics bool
}

func profileIdentity(p servercfg.Profile) string {
	b := append(append([]byte("ITOM-mailstream-profile\x00"), p.Server[:]...), []byte("\x00"+p.User.ID)...)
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
	if p.Schema != 1 || p.Kind != "itom-imap-probe" || !p.User.Enabled {
		return nil, nil, servercfg.ErrConfig
	}
	if len(p.Accounts) < accountpolicy.MinimumAccounts {
		return nil, nil, ErrInsufficientAccounts
	}
	if err := (servercfg.Config{Schema: 1, Server: p.Server, Provider: p.Provider, Users: []servercfg.User{p.User}, Accounts: p.Accounts, Transport: p.Transport}).Validate(); err != nil {
		return nil, nil, err
	}
	if p.MaximumAllocatedAccounts < 0 || (p.MaximumAllocatedAccounts > 0 && (p.MaximumAllocatedAccounts < accountpolicy.MinimumAccounts || p.MaximumAllocatedAccounts > len(p.Accounts))) {
		return nil, nil, servercfg.ErrConfig
	}
	limits := p.Transport.Effective()
	// Each peer bootstraps on one control socket. An admitted pair adds
	// six sockets, giving four real lines per account at each endpoint.
	baseline := accountpolicy.BaselineCount(len(p.Accounts), 1, 0)
	if limits.MaxGrantAccounts > 0 {
		baseline = min(baseline, limits.MaxGrantAccounts)
	}
	if p.MaximumAllocatedAccounts > 0 {
		baseline = min(baseline, p.MaximumAllocatedAccounts)
	}
	if limits.AccountSessions < 8 || limits.EndpointConnections < len(p.Accounts)+3*baseline {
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
	for _, a := range p.Accounts {
		if a.Mail.TLS != "tls" {
			clear(key)
			return nil, nil, errors.New("MAILSTREAM_TLS_REQUIRED")
		}
		account := mailstream.MailAccount{ServerCreatesControls: true, ID: a.ID, Host: a.Mail.Host, DialIP: a.Mail.DialIP, Port: a.Mail.Port, Username: a.Mail.Username, Password: a.Mail.Password, Dialer: d}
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
func StartClientWithOptions(ctx context.Context, p servercfg.Profile, dir string, d Dial, o ClientOptions) (client *Client, err error) {
	trace, err := newTrace(dir)
	if err != nil {
		return nil, err
	}
	stage := "PROFILE"
	configHash := profileConfigHash(p)
	var progressMu sync.Mutex
	var observedSession *mailstream.Session
	report := func(failure string, link *mailstream.CompactConnection) {
		progressMu.Lock()
		defer progressMu.Unlock()
		n := 0
		if link != nil {
			snap := link.Snapshot()
			n = snap.Ready + snap.Writers + snap.ControlWriters + snap.Data
		}
		progress := StartupProgress{Stage: stage, ConfigHash: configHash, FailureReason: failure, SelectedLines: n, TotalLines: mailstream.ConnectionsPerAccount * len(p.Accounts)}
		record := map[string]any{"Event": "startup", "Revision": TransportRevision, "Progress": progress, "SampledAtMS": time.Now().UnixMilli()}
		if link != nil {
			record["Mail"] = link.Snapshot()
		}
		if observedSession != nil {
			record["Session"] = observedSession.Snapshot()
		}
		if failure != "" && link != nil {
			record["Events"] = link.Events()
			record["Metrics"] = link.TraceSnapshot()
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
			err = &startupError{stage, err}
		}
	}()
	accounts, key, err := profileAccounts(p, d, o.TLSConfig)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	life, cancel := context.WithCancel(ctx)
	stage = "STORAGE"
	report("", nil)
	registry, err := v160.OpenRegistry(filepath.Join(dir, "compact-registry.db"))
	if err != nil {
		cancel()
		return nil, err
	}
	owned := false
	var link *mailstream.CompactConnection
	defer func() {
		if !owned {
			if link != nil {
				_ = link.Close()
			}
			cancel()
			_ = registry.Close()
		}
	}()
	startup, stop := context.WithTimeout(life, 45*time.Second)
	defer stop()
	fenced, e := registry.FencedSessions()
	if e != nil {
		return nil, e
	}
	if e := recoverStartupDebt(startup, registry, accounts, true, trace); e != nil {
		return nil, e
	}
	bootstrap := make([]int, 0, len(accounts))
	if accountpolicy.ControllerEnabled(len(accounts)) && len(o.PreviousAccounts) > 0 {
		previous := make(map[string]bool, len(o.PreviousAccounts))
		for _, id := range o.PreviousAccounts {
			previous[id] = true
		}
		for wantPrevious := range 2 {
			for i, account := range accounts {
				if previous[account.ID] == (wantPrevious == 1) {
					bootstrap = append(bootstrap, i)
				}
			}
		}
	} else {
		for i := range accounts {
			bootstrap = append(bootstrap, i)
		}
	}
	for retry := 0; ; retry++ {
		boot := 0
		if accountpolicy.ControllerEnabled(len(accounts)) {
			boot = bootstrap[retry%len(bootstrap)]
		}
		ordered := append(append([]mailstream.MailAccount(nil), accounts[boot:]...), accounts[:boot]...)
		link, err = mailstream.ConnectCompactEndpointWithLimit(startup, life, registry, v160.UserID(p.User.ID), key, ordered, p.MaximumAllocatedAccounts, func(next string) { stage = next; report("", nil) })
		if err == nil {
			break
		}
		report(failureCode(err), nil)
		retries := 2
		if len(fenced) > 0 {
			retries = 5
		}
		if accountpolicy.ControllerEnabled(len(accounts)) {
			retries = len(accounts) - 1
		}
		if !errors.Is(err, mailstream.ErrBusy) {
			if !errors.Is(err, mailstream.ErrClosed) || retry >= 1 {
				return nil, err
			}
		} else if retry >= retries {
			return nil, err
		}
		select {
		case <-startup.Done():
			return nil, startup.Err()
		case <-time.After(75 * time.Millisecond):
		}
	}
	session := link.Session
	client = &Client{session: session, link: link, registry: registry, profile: p, cancel: cancel, trace: trace, diagnostics: o.Diagnostics}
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
	// Do not report a healthy VPN on one or two complete data paths.
	for usableAccounts(link.Snapshot()) < accountpolicy.MinimumAccounts {
		select {
		case <-startup.Done():
			session.Close()
			return nil, ErrInsufficientAccounts
		case <-session.Done():
			cause := session.Err()
			session.Close()
			if cause != nil {
				return nil, cause
			}
			return nil, ErrInsufficientAccounts
		case <-time.After(50 * time.Millisecond):
		}
	}
	if err = verifyDataPath(startup, session); err != nil {
		if cause := session.Err(); cause != nil {
			err = errors.Join(err, cause)
		}
		session.Close()
		return nil, err
	}
	// OPEN/OPEN_OK and the authenticated bidirectional random data echo have
	// already proved the path. Do not spend another blocking carrier round
	// solely to initialize an RTT metric. A dead or canceled session still
	// cannot enter READY.
	if err = startup.Err(); err != nil {
		session.Close()
		return nil, err
	}
	select {
	case <-session.Done():
		err = session.Err()
		if err == nil {
			err = mailstream.ErrClosed
		}
		return nil, err
	default:
	}
	progressMu.Lock()
	stage = "READY"
	progressMu.Unlock()
	report("", link)
	recordRuntime := func(final bool) {
		event := map[string]any{"Event": "client_runtime", "Final": final, "Revision": TransportRevision, "ProbeScope": "ingress_session_echo", "StartupPathScope": "ingress_local_echo", "Client": client.Snapshot(), "Session": session.Snapshot(), "Mail": link.Snapshot(), "SampledAtMS": time.Now().UnixMilli()}
		if o.FrontendDiagnostics != nil {
			event["Native"] = o.FrontendDiagnostics()
		}
		_ = trace.record(event)
		if metrics := link.TraceSnapshot(); metrics != nil {
			_ = trace.record(map[string]any{"Event": "compact_metrics", "Final": final, "Revision": TransportRevision, "User": p.User.ID, "Metrics": metrics, "SampledAtMS": time.Now().UnixMilli()})
		}
	}
	recordRuntime(false)
	owned = true
	// Compact live physical grants are not implemented yet. Do not send legacy account-set frames.
	client.workers.Add(1)
	go func() {
		defer client.workers.Done()
		sample := func() {
			probe, done := context.WithTimeout(life, 5*time.Second)
			_, _ = client.samplePing(probe)
			done()
		}
		// Use session lifetime, not the startup context canceled on return.
		// Failure remains visible in ProbeSnapshot and the next tick retries.
		if life.Err() == nil {
			sample()
		}
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-life.Done():
				session.Close()
				return
			case <-session.Done():
				cancel()
				return
			case <-ticker.C:
				sample()
			}
		}
	}()
	if o.Diagnostics && o.SampleAccountRTT {
		client.workers.Add(1)
		go client.sampleAccountRTT(life)
	}
	// Sample independently of the ping worker: a five-second ping timeout
	// must not suppress the evidence explaining that very stall.
	if o.Diagnostics {
		client.workers.Add(1)
		go func() {
			defer client.workers.Done()
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-life.Done():
					finalCtx, stop := context.WithTimeout(context.Background(), time.Second)
					recordRuntime(link.WaitFinalTrace(finalCtx))
					stop()
					return
				case <-ticker.C:
					recordRuntime(false)
				}
			}
		}()
	}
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
	if errors.Is(e.cause, ErrInsufficientAccounts) {
		return ErrInsufficientAccounts.Error()
	}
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
		c.session.Close()
		c.link.Close()
		c.cancel()
		c.workers.Wait()
		if c.registry != nil {
			c.registry.Close()
		}
	})
	return nil
}
func (c *Client) samplePing(ctx context.Context) (time.Duration, error) {
	started := time.Now()
	d, err := c.session.Ping(ctx)
	if c.diagnostics && c.trace != nil {
		_ = c.trace.record(map[string]any{"Event": "client_probe", "Revision": TransportRevision, "ProbeScope": "ingress_session_echo", "StartedAtUS": started.UnixMicro(), "ElapsedUS": time.Since(started).Microseconds(), "RTTUS": d.Microseconds(), "Failure": failureCode(err)})
	}
	if err == nil {
		c.session.ObserveApplicationRTT(d)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.probe.SampledAtMS = time.Now().UnixMilli()
	if err != nil {
		c.probe.Failures++
		c.probe.Failure = failureCode(err)
	} else {
		c.probe.Samples++
		c.probe.RTTMillis = d.Milliseconds()
		c.probe.Failure = ""
	}
	return d, err
}
func (c *Client) Ping(ctx context.Context) (time.Duration, error) { return c.samplePing(ctx) }
func (c *Client) Probe() ProbeSnapshot                            { c.mu.Lock(); defer c.mu.Unlock(); return c.probe }
func (c *Client) Stats() Stats                                    { return c.Snapshot().Stats }

// AllocatedAccountIDs takes a snapshot before a failed bearer is retired.
func (c *Client) AllocatedAccountIDs() []string {
	var ids []string
	for _, line := range c.link.Snapshot().Lines {
		if line.Allocated {
			ids = append(ids, line.Account)
		}
	}
	return ids
}

func (c *Client) RebindPaths(ctx context.Context) error {
	return c.link.RebindPaths(ctx)
}

func (c *Client) Failure() string {
	if c.session.Err() != nil {
		return "MAILSTREAM_STOPPED"
	}
	return ""
}
func (c *Client) Snapshot() ClientSnapshot {
	c.snapshotMu.Lock()
	defer c.snapshotMu.Unlock()
	mail := c.link.Snapshot()
	streams := c.session.ActiveStreamCount()
	capacity := mailstream.ConnectionsPerAccount * mail.AllocatedAccounts
	s := ClientSnapshot{UsableAccounts: usableAccounts(mail), MinimumAccountsDegraded: usableAccounts(mail) < accountpolicy.MinimumAccounts, Stats: Stats{TotalLines: capacity, TCP: streams}, TransportStreams: streams, SampledAtMS: time.Now().UnixMilli(), ConfiguredAccounts: len(c.profile.Accounts), AllocatedAccounts: mail.AllocatedAccounts, AssignedSocketCapacity: capacity, GrantNegotiated: mail.GrantNegotiated}
	if mail.GrantNegotiated {
		target := c.session.ActiveAccountLimit()
		if target <= 0 || target > mail.AllocatedAccounts {
			target = mail.AllocatedAccounts
		}
		s.TargetSocketCapacity = target * mailstream.ConnectionsPerAccount
	}
	for _, line := range mail.Lines {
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
		lineCapacity := 0
		if line.Allocated {
			lineCapacity = mailstream.ConnectionsPerAccount
		}
		s.Lines = append(s.Lines, LineDiagnostic{Account: account, AccountID: line.Account, Stage: line.Stage, ReadinessReason: line.Failure, Ready: active == mailstream.ConnectionsPerAccount, ActiveLines: active, TotalLines: lineCapacity,
			RTTMillis: line.RTTMillis, RTTFresh: line.RTTFresh, IMAPLatencyMillis: line.IMAPLatencyMillis, IMAPLatencyFresh: line.IMAPLatencyFresh,
			UploadBytes: line.UploadBytes, DownloadBytes: line.DownloadBytes, ControlMessageReservations: line.ControlMessageReservations, ControlMessageLimit: line.ControlMessageLimit, ControlBackpressure: line.ControlBackpressure})
	}
	c.mu.Lock()
	c.sampleAccountRates(s.Lines, time.Now())
	s.RTTMillis = c.probe.RTTMillis
	s.Events = append([]string(nil), c.events...)
	c.mu.Unlock()
	return s
}
func (c *Client) Diagnostics() string {
	raw, _ := json.Marshal(map[string]any{"Revision": TransportRevision, "ProbeScope": "ingress_session_echo", "StartupPathScope": "ingress_local_echo", "Client": c.Snapshot(), "Session": c.session.Snapshot(), "Mail": c.link.Snapshot(), "Events": c.link.Events(), "Probe": c.Probe()})
	return string(raw)
}
func (c *Client) RecordNetworkEvent(code string, handle int64) {
	if len(code) == 0 || len(code) > 64 {
		return
	}
	for _, r := range code {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return
		}
	}
	if c.diagnostics && strings.HasPrefix(code, "NETWORK_") {
		row := map[string]any{"Event": "network_transition", "Revision": TransportRevision, "Code": code, "SampledAtMS": time.Now().UnixMilli(), "Session": c.link.Key().Session.String()}
		if handle != 0 && strings.HasPrefix(code, "NETWORK_ANDROID_") {
			row["NetworkHandle"] = handle
		}
		_ = c.trace.record(row)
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

func diagnosticPath(dir string) string { return filepath.Join(dir, "transport-trace.jsonl") }

func (c *Client) PingAccount(ctx context.Context, account string) (time.Duration, error) {
	return c.session.PingAccount(ctx, account)
}
