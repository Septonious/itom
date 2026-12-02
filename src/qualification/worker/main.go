// Compiled unchanged against either frozen RC2 or the candidate core module.
// The adapter changes only permission to reach the two local fixture origins.
// It never replaces the production transport, grants, crypto, or mailbox dialer.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"itom.local/core/socks"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	bolt "go.etcd.io/bbolt"
	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
	"itom.local/core/tunnel"
	"itom.local/core/wire"
)

type performanceClient interface {
	Close() error
	Diagnostics() string
	PingAccount(context.Context, string) (time.Duration, error)
	Stats() tunnel.Stats
	Open(context.Context, wire.Connect) (socks.Stream, netip.AddrPort, error)
}

type providerConfig struct {
	ClientPort         int `json:"client_port"`
	ServerPort         int `json:"server_port"`
	Root, Key, Metrics string
	Accounts           int
	CellularCycle      bool `json:"cellular_cycle"`
}
type clock struct {
	mu              sync.Mutex
	start           time.Time
	buckets         []uint64
	total           uint64
	last, sendUntil time.Time
	maxGap          time.Duration
	firstByStream   map[string]float64
	streamProgress  map[string]flowProgress
}

func (c *clock) add(n int, stream string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if _, ok := c.firstByStream[stream]; !ok {
		c.firstByStream[stream] = float64(now.Sub(c.start).Microseconds()) / 1000
	}
	c.noteGap(now)
	c.noteStreamBytesLocked(stream, n, now)
	c.last = now
	c.total += uint64(n)
	i := int(now.Sub(c.start) / (500 * time.Millisecond))
	for len(c.buckets) <= i {
		c.buckets = append(c.buckets, 0)
	}
	c.buckets[i] += uint64(n)
}
func (c *clock) result() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.noteGap(time.Now())
	if !c.sendUntil.IsZero() {
		end := time.Now()
		if end.After(c.sendUntil) {
			end = c.sendUntil
		}
		required := int((end.Sub(c.start) + (500 * time.Millisecond) - 1) / (500 * time.Millisecond))
		for len(c.buckets) < required {
			c.buckets = append(c.buckets, 0)
		}
	}
	rates := make([]float64, len(c.buckets))
	for i, b := range c.buckets {
		rates[i] = float64(b) * 8 / 0.5 / 1e6
	}
	first := make(map[string]float64, len(c.firstByStream))
	for stream, ms := range c.firstByStream {
		first[stream] = ms
	}
	return map[string]any{"first_verified_ms_by_stream": first, "stream_progress": c.copyStreamProgressLocked(), "verified_bytes": c.total, "half_second_mbps": rates, "max_receiver_gap_after_ramp_ms": float64(c.maxGap.Microseconds()) / 1000}
}

// Caller holds mu. Count any 500 ms gap during the active sending interval,
// including gaps that straddle two nonempty half-second buckets.
func (c *clock) noteGap(now time.Time) {
	if c.sendUntil.IsZero() {
		return
	}
	begin := c.last
	if begin.Before(c.start.Add(2 * time.Second)) {
		begin = c.start.Add(2 * time.Second)
	}
	end := now
	if end.After(c.sendUntil) {
		end = c.sendUntil
	}
	if gap := end.Sub(begin); gap > c.maxGap {
		c.maxGap = gap
	}
}

func (c *clock) stop(duration time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.start.Add(duration)
}

type accountSample struct {
	Account string  `json:"account"`
	Phase   string  `json:"phase"`
	SinceMS int64   `json:"since_ms"`
	RTTMS   float64 `json:"rtt_ms"`
	Error   string  `json:"error,omitempty"`
}

// Join application probes to carrier traces by wall clock. Durations and the
// run-relative start use the worker's monotonic clock, including on failure.
type applicationProbe struct {
	Phase       string `json:"phase"`
	StartUnixUS int64  `json:"start_unix_us"`
	StartUS     int64  `json:"since_start_us"`
	ElapsedUS   int64  `json:"elapsed_us"`
	Error       string `json:"error,omitempty"`
}

type result struct {
	ApplicationProbes            []applicationProbe `json:"application_probes,omitempty"`
	Handover                     map[string]any     `json:"handover,omitempty"`
	RecoveryCompletedBeforePhase int                `json:"recovery_completed_before_phase,omitempty"`
	InitialRecoveredClientBytes  int64              `json:"initial_recovered_client_bytes,omitempty"`
	Inventory                    int                `json:"configured_accounts"`
	EncryptedExit                bool               `json:"encrypted_exit"`
	ExitRTTMS                    int64              `json:"exit_rtt_ms"`
	Granted                      []string           `json:"granted_accounts"`
	Version                      string             `json:"version"`
	Success                      bool               `json:"success"`
	Stage                        string             `json:"stage"`
	Error                        string             `json:"error,omitempty"`
	StartupMS                    int64              `json:"startup_ms"`
	IdleMS, LoadedMS, AfterMS    []float64
	TransportIdleMS              []float64 `json:"transport_idle_ms,omitempty"`
	TransportIdleFailures        uint64    `json:"transport_idle_failures,omitempty"`
	Phases                       []map[string]any
	ProviderAfterShutdown        any `json:"provider_after_shutdown,omitempty"`
	Provider                     any
	Diagnostics                  json.RawMessage   `json:"diagnostics,omitempty"`
	FieldBursts                  []fieldBurstPhase `json:"field_bursts,omitempty"`
	Light                        []lightPhase      `json:"light,omitempty"`
	AccountSamples               []accountSample   `json:"account_samples,omitempty"`
	Targets                      map[string]bool   `json:"targets"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() (err error) {
	config := flag.String("provider", "", "provider descriptor")
	out := flag.String("out", "", "result JSON")
	state := flag.String("state", "", "private state directory")
	label := flag.String("label", "", "immutable source label")
	frontend := flag.String("frontend", "direct", "direct or actual native TUN application path")
	probeTimeout := flag.Duration("probe-timeout", 3*time.Second, "application echo deadline; 30s only in abrupt rate-collapse recovery model")
	duration := flag.Duration("duration", 12*time.Second, "application send duration per phase")
	recoveredVector := flag.String("recovered-client-bytes", "", "generated fixture only: exact per-account conservative crash debts")
	downloadFirst := flag.Bool("download-first", false, "match download/upload speedtest ordering")
	recoveredMiB := flag.Int("recovered-client-mib", 0, "conservative crash-retention debt per client account, seeded only in generated fixture state")
	cycles := flag.Int("cycles", 1, "complete speedtests in the same VPN session")
	streams := flag.Int("streams", 1, "simultaneous streams per direction")
	uploadStreams := flag.Int("upload-streams", 0, "optional independent upload stream count")
	timedSpeedtest := flag.Bool("timed-speedtest", false, "record expected deadline-aborted download requests, including pending headers")
	duplex := flag.Bool("duplex", false, "simultaneous upload and download")
	cancelDownload := flag.Duration("cancel-download-after", 0, "simulate a timed speedtest abandoning its download, then verify a new HTTPS connection")
	transportIdle := flag.Duration("transport-idle-only", 0, "diagnostic only: sample native transport heartbeat without opening application TCP streams")
	idleObserve := flag.Duration("idle-observe", 0, "minimum observation time before load")
	idleProbes := flag.Int("idle-probes", 20, "small HTTPS messages before load")
	postProbes := flag.Int("post-probes", 12, "small HTTPS messages after load")
	cpu := flag.String("cpu", "", "CPU profile")
	minimumReadyAccounts := flag.Int("minimum-ready-accounts", 0, "explicit degraded fixture only: minimum ready account roles before transferring")
	fieldBursts := flag.Int("field-bursts", 0, "RC3 trace-derived TLS open bursts; no bulk workload")
	lightCycles := flag.Int("light-cycles", 0, "cycles of simultaneous TCP opens, bidirectional bursts and true application idle")
	activeGrant := flag.Int("active-grant", 0, "number of provisioned accounts in the fixed qualification grant; zero uses all")
	productionGrant := flag.Bool("production-grant", false, "exercise production grant negotiation with the complete profile")
	cellular := flag.Bool("cellular", false, "enable production cellular controller and directional pacing")
	exitRTT := flag.Duration("exit-rtt", 0, "additional inter-VPS round trip in encrypted-exit fixture")
	encryptedExit := flag.Bool("encrypted-exit", false, "use authenticated TLS foreign-exit fixture")
	handoverOverlap := flag.Bool("handover-overlap", false, "verify protected socket migration on the same established TLS stream")
	handoverOutage := flag.Duration("handover-outage", 0, "simulate protected socket outage and bearer replacement; verify fresh native TLS after recovery")
	accountProbes := flag.Bool("account-probes", false, "rotate real same-mailbox request/reply probes throughout the workload")
	flag.Parse()
	if *transportIdle < 0 || *transportIdle > 120*time.Second || *transportIdle > 0 && (*frontend != "native-tun" || *accountProbes || *lightCycles != 0 || *handoverOutage != 0 || *handoverOverlap) {
		return errors.New("invalid idle-only fixture")
	}
	if *handoverOutage < 0 || *handoverOutage > 30*time.Second || ((*handoverOutage > 0 || *handoverOverlap) && *frontend != "native-tun") || (*handoverOutage > 0 && *handoverOverlap) {
		return errors.New("invalid handover fixture")
	}
	if *exitRTT < 0 || *exitRTT > 500*time.Millisecond || *exitRTT > 0 && !*encryptedExit {
		return errors.New("invalid exit RTT")
	}
	if *fieldBursts < 0 || *fieldBursts > 6 || *fieldBursts > 0 && (*frontend != "native-tun" || *lightCycles != 0 || *transportIdle != 0 || *handoverOutage != 0) {
		return errors.New("invalid field burst fixture")
	}
	if *lightCycles < 0 || *lightCycles > 5 {
		return errors.New("invalid light workload cycle count")
	}
	if *uploadStreams < 0 || *uploadStreams > 48 || *timedSpeedtest && (*cancelDownload <= 0 || *duplex || !*downloadFirst) {
		return errors.New("invalid timed speedtest fixture")
	}
	if *recoveredMiB < 0 || *recoveredMiB > 64 || *cycles < 1 || *cycles > 5 {
		return errors.New("cycles must be 1..5")
	}
	if *cpu != "" {
		f, e := os.Create(*cpu)
		if e != nil {
			return e
		}
		if e = pprof.StartCPUProfile(f); e != nil {
			return e
		}
		defer func() { pprof.StopCPUProfile(); f.Close() }()
	}
	r := result{Version: *label, Stage: "configuration", EncryptedExit: *encryptedExit, ExitRTTMS: exitRTT.Milliseconds()}
	// Preserve bounded local fixture traces on functional failure as well.
	defer func() {
		for _, side := range []string{"server", "client"} {
			for _, suffix := range []string{"", ".1", ".2"} {
				traceDir := filepath.Join(*state, side)
				if side == "client" && *frontend != "direct" {
					traceDir = filepath.Join(traceDir, "transport")
				}
				body, e := os.ReadFile(filepath.Join(traceDir, "transport-trace.jsonl"+suffix))
				if e == nil && len(body) <= 12<<20 {
					_ = os.WriteFile(filepath.Join(filepath.Dir(*out), *label+"-"+side+"-trace.jsonl"+suffix), body, 0600)
				}
			}
		}
	}()
	defer func() {
		if err != nil {
			r.Error = err.Error()
		}
		body, _ := json.MarshalIndent(r, "", "  ")
		_ = os.WriteFile(*out, body, 0600)
	}()
	raw, err := os.ReadFile(*config)
	if err != nil {
		return err
	}
	var p providerConfig
	if err = json.Unmarshal(raw, &p); err != nil {
		return err
	}
	defer func() {
		response, e := (&http.Client{Timeout: 2 * time.Second}).Get(p.Metrics)
		if e == nil {
			defer response.Body.Close()
			_ = json.NewDecoder(response.Body).Decode(&r.ProviderAfterShutdown)
		}
	}()
	budget := time.Duration(*lightCycles)*75*time.Second + 2*(*duration)*time.Duration(*cycles) + 90*time.Second + *transportIdle + *idleObserve
	if *recoveredMiB > 0 || *recoveredVector != "" {
		budget += 60*time.Second + 2*(*duration)
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	cert, err := tls.LoadX509KeyPair(p.Root, p.Key)
	if err != nil {
		return err
	}
	rootPEM, err := os.ReadFile(p.Root)
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(rootPEM) {
		return errors.New("fixture root invalid")
	}
	up, down := &clock{}, &clock{}
	origin := http.Server{ReadHeaderTimeout: 10 * time.Second}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "fresh HTTPS works") })
	mux.HandleFunc("/upload", func(w http.ResponseWriter, q *http.Request) {
		defer q.Body.Close()
		buffer := make([]byte, 64<<10)
		offset := uint64(0)
		for {
			n, e := q.Body.Read(buffer)
			if n > 0 {
				if !valid(buffer[:n], offset) {
					http.Error(w, "integrity", 500)
					return
				}
				offset += uint64(n)
				up.add(n, q.Header.Get("X-ITOM-Fixture-Stream"))
			}
			if e == io.EOF {
				up.noteStreamStage(q.Header.Get("X-ITOM-Fixture-Stream"), "origin_eof", offset)
				break
			}
			if e != nil {
				return
			}
		}
		fmt.Fprintf(w, "%d", offset)
	})
	mux.HandleFunc("/download", func(w http.ResponseWriter, q *http.Request) {
		buffer := make([]byte, 64<<10)
		offset := uint64(0)
		stop := down.stop(*duration)
		defer func() { down.noteStreamStage(q.Header.Get("X-ITOM-Fixture-Stream"), "writer_done", offset) }()
		for time.Now().Before(stop) {
			fill(buffer, offset)
			n, e := w.Write(buffer)
			offset += uint64(n)
			if e != nil {
				return
			}
		}
	})
	origin.Handler = mux
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	go origin.Serve(listener)
	defer origin.Close()
	echo, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	defer echo.Close()
	go func() {
		for {
			conn, e := echo.Accept()
			if e != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	cfg, err := servercfg.New("performance-fixture")
	if err != nil {
		return err
	}
	user, err := cfg.AddUser("fixture")
	if err != nil {
		return err
	}
	cfg.DiagnosticsMode = "on"
	cfg.Transport = servercfg.Transport{AccountSessions: 10, EndpointConnections: 128, LoginParallelism: 4, Participants: 1}
	if *productionGrant && *activeGrant > 0 {
		cfg.Transport.MaxGrantAccounts = *activeGrant
	}
	r.Inventory = p.Accounts
	grant := *activeGrant
	if grant == 0 {
		grant = p.Accounts
	}
	if grant < 1 || grant > p.Accounts {
		return errors.New("invalid fixed account grant")
	}
	configured := grant
	if *productionGrant {
		if p.Accounts < 10 || grant != (p.Accounts+1)/2 || *minimumReadyAccounts != 0 {
			return errors.New("production grant fixture requires full single-user allocation")
		}
		configured = p.Accounts
	}
	for i := 0; i < configured; i++ {
		name := fmt.Sprintf("a%02d", i+1)
		if !*productionGrant {
			r.Granted = append(r.Granted, name)
		}
		cfg.Accounts = append(cfg.Accounts, servercfg.Account{ID: name, Mail: mailbox.Config{Host: "127.0.0.1", Port: p.ServerPort, TLS: "tls", Username: name, Password: "fixture-only"}})
	}
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- serveFixture(ctx, cfg, filepath.Join(*state, "server"), listener.Addr().String(), echo.Addr().String(), *encryptedExit, *exitRTT)
	}()
	defer func() {
		cancel()
		select {
		case <-serverDone:
		case <-time.After(5 * time.Second):
		}
	}()
	profile := servercfg.Profile{Schema: 1, Kind: "itom-imap-probe", Server: cfg.Server, Provider: cfg.Provider, User: user, Accounts: append([]servercfg.Account(nil), cfg.Accounts...), Transport: cfg.Transport}
	for i := range profile.Accounts {
		profile.Accounts[i].Mail.Port = p.ClientPort
	}
	var recoveredAmounts []uint64
	if *recoveredVector != "" {
		if *recoveredMiB != 0 {
			return errors.New("choose one recovered-debt fixture")
		}
		parts := strings.Split(*recoveredVector, ",")
		if len(parts) != len(profile.Accounts) {
			return errors.New("recovered debt vector length")
		}
		for _, part := range parts {
			amount, e := strconv.ParseUint(part, 10, 64)
			if e != nil || amount > 64<<20 {
				return errors.New("invalid recovered debt amount")
			}
			recoveredAmounts = append(recoveredAmounts, amount)
		}
	}
	if *recoveredMiB > 0 {
		for range profile.Accounts {
			recoveredAmounts = append(recoveredAmounts, uint64(*recoveredMiB)*(1<<20))
		}
	}
	if len(recoveredAmounts) > 0 {
		if *label != "candidate" {
			return errors.New("recovered debt fixture is candidate-only")
		}
		if err = seedRecoveredAmounts(filepath.Join(*state, "client"), profile, recoveredAmounts); err != nil {
			return err
		}
		for _, amount := range recoveredAmounts {
			r.InitialRecoveredClientBytes += int64(amount)
		}
	}
	r.Stage = "startup"
	started := time.Now()
	client, err := startPerformanceClient(ctx, profile, filepath.Join(*state, "client"), *frontend, *cellular)
	if err != nil {
		return err
	}
	defer client.Close()
	defer func() { r.Diagnostics = json.RawMessage(client.Diagnostics()) }()
	ready := time.NewTimer(45 * time.Second)
	defer ready.Stop()
	requiredLines := client.Stats().TotalLines
	if *productionGrant {
		requiredLines = grant * 4
	}
	if *minimumReadyAccounts > 0 {
		if *minimumReadyAccounts > grant {
			return errors.New("invalid minimum account count")
		}
		requiredLines = client.Stats().TotalLines / grant * (*minimumReadyAccounts)
	}
	for client.Stats().ActiveLines < requiredLines {
		select {
		case e := <-serverDone:
			return fmt.Errorf("server startup: %v", e)
		case <-ready.C:
			return fmt.Errorf("readiness: %+v", client.Stats())
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	if *productionGrant {
		var diag struct {
			Mail struct {
				Accounts   int  `json:"accounts"`
				Allocated  int  `json:"allocated_accounts"`
				Negotiated bool `json:"grant_negotiated"`
				Lines      []struct {
					Account   string `json:"account"`
					Allocated bool   `json:"allocated"`
				} `json:"lines"`
			}
		}
		if err = json.Unmarshal([]byte(client.Diagnostics()), &diag); err != nil {
			return err
		}
		if !diag.Mail.Negotiated || diag.Mail.Accounts != p.Accounts || diag.Mail.Allocated != grant || client.Stats().TotalLines != requiredLines {
			return fmt.Errorf("production grant mismatch: configured=%d allocated=%d negotiated=%v stats=%+v", diag.Mail.Accounts, diag.Mail.Allocated, diag.Mail.Negotiated, client.Stats())
		}
		for _, line := range diag.Mail.Lines {
			if line.Allocated {
				r.Granted = append(r.Granted, line.Account)
			}
		}
		if len(r.Granted) != grant {
			return errors.New("production grant inventory mismatch")
		}
	}
	r.StartupMS = time.Since(started).Milliseconds()
	if *transportIdle > 0 {
		r.Stage = "transport_idle"
		type snapshot struct {
			Probe  tunnel.ProbeSnapshot
			Native struct{ OpenAttempts, OpenEstablished uint64 }
		}
		read := func() (snapshot, error) {
			var snap snapshot
			e := json.Unmarshal([]byte(client.Diagnostics()), &snap)
			return snap, e
		}
		first, e := read()
		if e != nil {
			return e
		}
		previous := first.Probe.SampledAtMS
		deadline := time.NewTimer(*transportIdle)
		defer deadline.Stop()
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-deadline.C:
				final, e := read()
				if e != nil {
					return e
				}
				r.TransportIdleFailures = final.Probe.Failures - first.Probe.Failures
				if final.Native.OpenAttempts != first.Native.OpenAttempts || final.Native.OpenEstablished != first.Native.OpenEstablished {
					return errors.New("application traffic in transport-idle fixture")
				}
				if len(r.TransportIdleMS) < int(*transportIdle/(2*time.Second))-2 || r.TransportIdleFailures != 0 {
					return errors.New("insufficient successful idle heartbeat evidence")
				}
				r.Stage = "transport_idle_complete"
				r.Success = true
				return nil
			case <-tick.C:
				snap, e := read()
				if e != nil {
					return e
				}
				if snap.Probe.SampledAtMS > previous {
					previous = snap.Probe.SampledAtMS
					if snap.Probe.Failure == "" && snap.Probe.RTTMillis > 0 {
						r.TransportIdleMS = append(r.TransportIdleMS, float64(snap.Probe.RTTMillis))
					}
				}
			}
		}
	}
	var probePhase atomic.Value
	probePhase.Store("idle")
	if *accountProbes {
		stopScheduling := make(chan struct{})
		var done sync.WaitGroup
		done.Add(1)
		go func() {
			defer done.Done()
			for ordinal := 0; ; ordinal++ {
				select {
				case <-stopScheduling:
					return
				case <-ctx.Done():
					return
				default:
				}
				account := r.Granted[ordinal%len(r.Granted)]
				phase := probePhase.Load().(string)
				begin := time.Now()
				bounded, cancelProbe := context.WithTimeout(ctx, *probeTimeout)
				elapsed, e := client.PingAccount(bounded, account)
				cancelProbe()
				sample := accountSample{Account: account, Phase: phase, SinceMS: begin.Sub(started).Milliseconds(), RTTMS: float64(elapsed) / float64(time.Millisecond)}
				if e != nil {
					sample.Error = e.Error()
				}
				r.AccountSamples = append(r.AccountSamples, sample)
				select {
				case <-stopScheduling:
					return
				case <-time.After(25 * time.Millisecond):
				}
			}
		}()
		defer func() { close(stopScheduling); done.Wait() }()
	}
	open := func(call context.Context, port uint16) (net.Conn, error) {
		stream, _, e := client.Open(call, wire.Connect{Host: "127.0.0.1", Port: port})
		if e != nil {
			return nil, e
		}
		conn, ok := stream.(net.Conn)
		if !ok {
			stream.Close()
			return nil, errors.New("not net.Conn")
		}
		return conn, nil
	}
	chatRaw, err := open(ctx, uint16(echo.Addr().(*net.TCPAddr).Port))
	if err != nil {
		return err
	}
	defer chatRaw.Close()
	chat := tls.Client(chatRaw, &tls.Config{ServerName: "fixture.example", RootCAs: roots, MinVersion: tls.VersionTLS12})
	if err = chat.HandshakeContext(ctx); err != nil {
		return err
	}
	defer chat.Close()
	ping := func() (ms float64, err error) {
		start := time.Now()
		phase := probePhase.Load().(string)
		defer func() {
			sample := applicationProbe{Phase: phase, StartUnixUS: start.UnixMicro(), StartUS: start.Sub(started).Microseconds(), ElapsedUS: time.Since(start).Microseconds()}
			if err != nil {
				sample.Error = err.Error()
			}
			r.ApplicationProbes = append(r.ApplicationProbes, sample)
		}()
		_ = chat.SetDeadline(start.Add(*probeTimeout))
		body := []byte("small application message")
		if _, e := chat.Write(body); e != nil {
			return 0, e
		}
		got := make([]byte, len(body))
		if _, e := io.ReadFull(chat, got); e != nil {
			return 0, e
		}
		if string(body) != string(got) {
			return 0, errors.New("chat corruption")
		}
		return float64(time.Since(start).Microseconds()) / 1000, nil
	}
	r.Stage = "idle"
	mark := func() error {
		response, e := (&http.Client{Timeout: 2 * time.Second}).Get(strings.TrimSuffix(p.Metrics, "/metrics") + "/phase")
		if e != nil {
			return e
		}
		response.Body.Close()
		return nil
	}
	if err = mark(); err != nil {
		return err
	}
	idleStart := time.Now()
	for i := 0; i < *idleProbes || time.Since(idleStart) < *idleObserve; i++ {
		ms, e := ping()
		if e != nil {
			return e
		}
		r.IdleMS = append(r.IdleMS, ms)
		time.Sleep(40 * time.Millisecond)
	}
	if *handoverOverlap {
		r.Stage = "handover_overlap"
		probePhase.Store(r.Stage)
		native := client.(*nativePerformanceClient)
		r.Handover = map[string]any{"overlap": true}
		begin := time.Now()
		native.client.SetNetworkType("cellular")
		native.client.RebindNetwork()
		// Keep sending over the existing TLS connection during provider login.
		// Any silent generation replacement tears down this origin stream.
		var state struct {
			NetworkRebinding bool
			Error            string
			ActiveLines      int
		}
		for {
			if time.Since(begin) > 25*time.Second {
				return errors.New("overlapping handover recovery deadline")
			}
			ms, e := ping()
			if e != nil {
				return e
			}
			r.AfterMS = append(r.AfterMS, ms)
			if e := json.Unmarshal([]byte(native.client.Snapshot()), &state); e != nil {
				return e
			}
			if state.Error != "" {
				return fmt.Errorf("overlapping handover: %s", state.Error)
			}
			if !state.NetworkRebinding && state.ActiveLines == requiredLines {
				break
			}
		}
		r.Handover["ready_ms"] = time.Since(begin).Milliseconds()
		r.Handover["verified_same_tls_stream_echoes"] = len(r.AfterMS)
		r.Stage, r.Success = "complete", true
		return nil
	}
	if *handoverOutage > 0 {
		r.Stage = "handover"
		native, ok := client.(*nativePerformanceClient)
		if !ok {
			return errors.New("handover requires native frontend")
		}
		r.Handover = map[string]any{"outage_ms": handoverOutage.Milliseconds()}
		// Existing application TCP streams are not expected to migrate to a new
		// Noise generation. Keep the app stack alive; verify fresh TLS and bytes.
		native.blocked.Store(true)
		native.client.SetNetworkType("cellular")
		begin := time.Now()
		native.client.RebindNetwork()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(*handoverOutage):
		}
		response, e := (&http.Client{Timeout: 2 * time.Second}).Post(strings.TrimSuffix(p.Metrics, "/metrics")+"/handover", "", nil)
		if e != nil {
			return e
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNoContent {
			return errors.New("provider handover failed")
		}
		native.blocked.Store(false)
		restored := time.Now()
		native.client.RebindNetwork() // Android reports the newly usable bearer.
		// No fallback to direct and no healthy claim based solely on open sockets.
		for {
			var state struct {
				NetworkRebinding bool
				Error            string
				ActiveLines      int
			}
			if e := json.Unmarshal([]byte(native.client.Snapshot()), &state); e != nil {
				return e
			}
			if !state.NetworkRebinding && state.Error == "" && state.ActiveLines > 0 {
				break
			}
			if time.Since(restored) > 25*time.Second {
				return errors.New("native handover recovery deadline")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
		r.Handover["ready_after_restore_ms"] = time.Since(restored).Milliseconds()
		_ = chatRaw.Close()
		call, cancel := context.WithTimeout(ctx, 15*time.Second)
		raw, e := open(call, uint16(echo.Addr().(*net.TCPAddr).Port))
		if e != nil {
			cancel()
			return e
		}
		next := tls.Client(raw, &tls.Config{ServerName: "fixture.example", RootCAs: roots, MinVersion: tls.VersionTLS12})
		defer next.Close()
		if e = next.HandshakeContext(call); e != nil {
			cancel()
			return e
		}
		cancel()
		chat = next
		for i := 0; i < 6; i++ {
			ms, e := ping()
			if e != nil {
				return e
			}
			r.AfterMS = append(r.AfterMS, ms)
		}
		r.Handover["verified_echoes"] = len(r.AfterMS)
		r.Handover["verified_after_restore_ms"] = time.Since(restored).Milliseconds()
		r.Handover["total_ms"] = time.Since(begin).Milliseconds()
		r.Stage = "complete"
		r.Success = true
		r.Targets = targets(r)
		return nil
	}
	if *lightCycles > 0 || *fieldBursts > 0 {
		dial := func(ctx context.Context) (net.Conn, error) {
			raw, e := open(ctx, uint16(echo.Addr().(*net.TCPAddr).Port))
			if e != nil {
				return nil, e
			}
			t := tls.Client(raw, &tls.Config{ServerName: "fixture.example", RootCAs: roots, MinVersion: tls.VersionTLS12})
			if e = t.HandshakeContext(ctx); e != nil {
				raw.Close()
				return nil, e
			}
			return t, nil
		}
		if *fieldBursts > 0 {
			r.Stage = "field_bursts"
			if err = runFieldBursts(ctx, *fieldBursts, dial, ping, client.Diagnostics, &r.FieldBursts); err != nil {
				return err
			}
			r.Stage = "field_bursts_complete"
			r.Success = true
			return nil
		}
		if err = lightWorkload(ctx, *lightCycles, dial, ping, func(s string) { r.Stage = s; probePhase.Store(s) }, &r.Light); err != nil {
			return err
		}
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: false, MaxConnsPerHost: 2*(*streams) + 4, MaxIdleConnsPerHost: 2*(*streams) + 4, DialContext: func(call context.Context, _, _ string) (net.Conn, error) {
		return open(call, uint16(listener.Addr().(*net.TCPAddr).Port))
	}}
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, Timeout: *duration + 30*time.Second}
	phase := func(upload, download bool) error {
		name := "upload"
		if !upload {
			name = "download"
		}
		if upload && download {
			name = "duplex"
		}
		r.Stage = name
		probePhase.Store(name)
		if e := mark(); e != nil {
			return e
		}
		loadedStart := len(r.LoadedMS)
		begin := time.Now()
		up.mu.Lock()
		up.start = begin
		up.buckets = nil
		up.total = 0
		up.firstByStream = make(map[string]float64)
		up.streamProgress = nil
		up.last, up.sendUntil, up.maxGap = time.Time{}, time.Time{}, 0
		if upload {
			up.sendUntil = begin.Add(*duration)
		}
		up.mu.Unlock()
		down.mu.Lock()
		down.start = begin
		down.buckets = nil
		down.total = 0
		down.firstByStream = make(map[string]float64)
		down.streamProgress = nil
		down.last, down.sendUntil, down.maxGap = time.Time{}, time.Time{}, 0
		if download {
			down.sendUntil = begin.Add(*duration)
		}
		down.mu.Unlock()
		streamCount := *streams
		if upload && !download && *uploadStreams > 0 {
			streamCount = *uploadStreams
		}
		var abortedDownloads, completedDownloads, completedUploads atomic.Int64
		errs := make(chan error, 2*streamCount)
		var wg sync.WaitGroup
		for i := 0; i < streamCount; i++ {
			if upload {
				wg.Add(1)
				go func() {
					defer wg.Done()
					reader, writer := io.Pipe()
					defer reader.Close()
					sent := make(chan uint64, 1)
					go func() {
						buffer := make([]byte, 64<<10)
						offset := uint64(0)
						defer func() { up.noteStreamStage(strconv.Itoa(i), "writer_done", offset); sent <- offset }()
						for time.Since(begin) < *duration {
							fill(buffer, offset)
							n, e := writer.Write(buffer)
							offset += uint64(n)
							if e != nil {
								return
							}
						}
						writer.Close()
					}()
					request, e := http.NewRequestWithContext(ctx, http.MethodPost, "https://fixture.example/upload", reader)
					if e != nil {
						errs <- e
						return
					}
					request.Header.Set("Content-Type", "application/octet-stream")
					request.Header.Set("X-ITOM-Fixture-Stream", strconv.Itoa(i))
					response, e := httpClient.Do(request)
					if e != nil {
						reader.CloseWithError(e)
						errs <- e
						return
					}
					body, e := io.ReadAll(response.Body)
					response.Body.Close()
					if e != nil {
						errs <- e
						return
					}
					if response.StatusCode != 200 {
						errs <- fmt.Errorf("upload response %d", response.StatusCode)
						return
					}
					received, e := strconv.ParseUint(string(body), 10, 64)
					if e != nil {
						errs <- e
						return
					}
					if count := <-sent; received != count {
						errs <- fmt.Errorf("upload truncation: received %d sent %d", received, count)
						return
					}
					up.noteStreamStage(strconv.Itoa(i), "response_verified", received)
					completedUploads.Add(1)
				}()
			}
			if download {
				wg.Add(1)
				go func() {
					defer wg.Done()
					requestCtx := ctx
					stopRequest := func() {}
					if *cancelDownload > 0 {
						requestCtx, stopRequest = context.WithTimeout(ctx, *cancelDownload)
					}
					defer stopRequest()
					request, e := http.NewRequestWithContext(requestCtx, http.MethodGet, "https://fixture.example/download", nil)
					if e != nil {
						errs <- e
						return
					}
					request.Header.Set("X-ITOM-Fixture-Stream", strconv.Itoa(i))
					response, e := httpClient.Do(request)
					if e != nil {
						if *timedSpeedtest && errors.Is(requestCtx.Err(), context.DeadlineExceeded) {
							abortedDownloads.Add(1)
							return
						}
						errs <- e
						return
					}
					defer response.Body.Close()
					buffer := make([]byte, 64<<10)
					offset := uint64(0)
					for {
						n, e := response.Body.Read(buffer)
						if n > 0 {
							if !valid(buffer[:n], offset) {
								errs <- errors.New("download corruption")
								return
							}
							offset += uint64(n)
							down.add(n, strconv.Itoa(i))
						}
						if e == io.EOF {
							completedDownloads.Add(1)
							return
						}
						if e != nil {
							if *cancelDownload > 0 && (offset > 128<<10 || *timedSpeedtest) && errors.Is(requestCtx.Err(), context.DeadlineExceeded) {
								abortedDownloads.Add(1)
								return
							}
							errs <- e
							return
						}
					}
				}()
			}
		}
		finished := make(chan time.Time, 1)
		go func() { wg.Wait(); finished <- time.Now() }()
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case completed := <-finished:
				close(errs)
				var joined error
				for e := range errs {
					joined = errors.Join(joined, e)
				}
				ur, dr := up.result(), down.result()
				if download && *timedSpeedtest && dr["verified_bytes"].(uint64) < uint64(streamCount)*(128<<10) {
					joined = errors.Join(joined, errors.New("timed download made insufficient verified progress"))
				}
				elapsed := completed.Sub(begin).Seconds()
				ur["full_phase_mbps"] = float64(ur["verified_bytes"].(uint64)) * 8 / elapsed / 1e6
				dr["full_phase_mbps"] = float64(dr["verified_bytes"].(uint64)) * 8 / elapsed / 1e6
				r.Phases = append(r.Phases, map[string]any{"name": name, "streams": streamCount, "deadline_aborted_downloads": abortedDownloads.Load(), "completed_downloads": completedDownloads.Load(), "completed_uploads": completedUploads.Load(), "elapsed_seconds": elapsed, "loaded_ms": append([]float64(nil), r.LoadedMS[loadedStart:]...), "send_seconds": duration.Seconds(), "upload": ur, "download": dr, "success": joined == nil})
				return joined
			case <-tick.C:
				ms, e := ping()
				if e != nil {
					if file, openErr := os.Create(filepath.Join(filepath.Dir(*out), *label+"-failure-goroutines.txt")); openErr == nil {
						_ = pprof.Lookup("goroutine").WriteTo(file, 2)
						file.Close()
					}
					// Record receiver progress even when an interactive timeout aborts the phase.
					r.Phases = append(r.Phases, map[string]any{"name": name, "streams": streamCount, "completed_downloads": completedDownloads.Load(), "completed_uploads": completedUploads.Load(), "elapsed_seconds": time.Since(begin).Seconds(), "send_seconds": duration.Seconds(), "loaded_ms": append([]float64(nil), r.LoadedMS[loadedStart:]...), "upload": up.result(), "download": down.result(), "success": false, "error": e.Error()})
					return fmt.Errorf("loaded ping: %w", e)
				}
				r.LoadedMS = append(r.LoadedMS, ms)
			}
		}
	}
	if p.CellularCycle {
		response, e := (&http.Client{Timeout: 2 * time.Second}).Post(strings.TrimSuffix(p.Metrics, "/metrics")+"/scenario-start", "", nil)
		if e != nil {
			return e
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNoContent {
			return errors.New("cellular scenario did not start")
		}
	}
	for cycle := 0; cycle < *cycles; cycle++ {
		transport.CloseIdleConnections() // Each speedtest opens fresh TLS.
		if *duplex {
			err = phase(true, true)
		} else {
			if *downloadFirst {
				if err = phase(false, true); err == nil {
					err = phase(true, false)
				}
			} else if err = phase(true, false); err == nil {
				err = phase(false, true)
			}
		}
		if err != nil {
			return err
		}
	}
	if len(recoveredAmounts) > 0 {
		r.Stage = "recovery_completion"
		stop := time.Now().Add(60 * time.Second)
		for {
			var snapshot struct {
				Mail struct {
					Recovered int64 `json:"recovered_retention_bytes"`
				}
			}
			if e := json.Unmarshal([]byte(client.Diagnostics()), &snapshot); e != nil {
				return e
			}
			if snapshot.Mail.Recovered == 0 {
				break
			}
			if time.Now().After(stop) {
				return errors.New("old retention debt did not reconcile within bounded post-load recovery")
			}
			ms, e := ping()
			if e != nil {
				return e
			}
			r.AfterMS = append(r.AfterMS, ms)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		// Retain all cold-start measurements, then verify useful bandwidth returns
		// after production has audited and released the old reservation.
		r.RecoveryCompletedBeforePhase = len(r.Phases)
		if err = phase(true, false); err != nil {
			return err
		}
		if err = phase(false, true); err != nil {
			return err
		}
	}
	r.Stage = "post_load"
	probePhase.Store("post_load")
	// A pre-existing chat stream alone cannot prove that new browser/TLS
	// connections still work after the speedtest resets its bulk streams.
	freshTransport := transport.Clone()
	defer freshTransport.CloseIdleConnections()
	freshResponse, freshErr := (&http.Client{Transport: freshTransport, Timeout: 5 * time.Second}).Get("https://fixture.example/health")
	if freshErr != nil {
		return fmt.Errorf("fresh HTTPS after load: %w", freshErr)
	}
	freshBody, freshErr := io.ReadAll(io.LimitReader(freshResponse.Body, 128))
	freshResponse.Body.Close()
	if freshErr != nil || string(freshBody) != "fresh HTTPS works" {
		return fmt.Errorf("fresh HTTPS body after load: %q %v", freshBody, freshErr)
	}
	if err = mark(); err != nil {
		return err
	}
	for i := 0; i < *postProbes; i++ {
		ms, e := ping()
		if e != nil {
			return e
		}
		r.AfterMS = append(r.AfterMS, ms)
	}
	response, e := (&http.Client{Timeout: 2 * time.Second}).Get(p.Metrics)
	if e != nil {
		return fmt.Errorf("live provider counters: %w", e)
	}
	defer response.Body.Close()
	if e := json.NewDecoder(response.Body).Decode(&r.Provider); e != nil {
		return fmt.Errorf("live provider counters: %w", e)
	}
	r.Stage = "complete"
	r.Success = true
	r.Targets = targets(r)
	return nil
}

func fill(body []byte, offset uint64) {
	for i := range body {
		at := offset + uint64(i)
		body[i] = byte((at*131 + (at>>8)*17 + 29) % 251)
	}
}
func valid(body []byte, offset uint64) bool {
	for i, b := range body {
		at := offset + uint64(i)
		if b != byte((at*131+(at>>8)*17+29)%251) {
			return false
		}
	}
	return true
}

func targets(r result) map[string]bool {
	t := map[string]bool{"idle_and_light_rtt": true, "loaded_rtt": true, "full_phase_100mbps": true, "ramp_100mbps_within_2s": true, "rolling_5s_100mbps": true, "no_half_second_stalls": true}
	for _, ms := range append(append([]float64(nil), r.IdleMS...), r.AfterMS...) {
		if ms > 300 {
			t["idle_and_light_rtt"] = false
		}
	}
	for _, ms := range r.LoadedMS {
		if ms > 2000 {
			t["loaded_rtt"] = false
		}
	}
	for _, phase := range r.Phases {
		for _, direction := range []string{"upload", "download"} {
			if phase["name"] != direction && phase["name"] != "duplex" {
				continue
			}
			value := phase[direction].(map[string]any)
			if value["full_phase_mbps"].(float64) < 100 {
				t["full_phase_100mbps"] = false
			}
			rates := value["half_second_mbps"].([]float64)
			if value["max_receiver_gap_after_ramp_ms"].(float64) >= 500 {
				t["no_half_second_stalls"] = false
			}
			for i, rate := range rates {
				if i >= 4 && float64(i+1)*.5 <= phase["send_seconds"].(float64) && rate == 0 {
					t["no_half_second_stalls"] = false
				}
			}
			reached := false
			for _, rate := range rates[:min(4, len(rates))] {
				if rate >= 100 {
					reached = true
				}
			}
			if !reached {
				t["ramp_100mbps_within_2s"] = false
			}
			for start := 4; start+10 <= len(rates) && float64(start+10)*.5 <= phase["elapsed_seconds"].(float64); start++ {
				sum := 0.0
				for _, rate := range rates[start : start+10] {
					sum += rate
				}
				if sum/10 < 100 {
					t["rolling_5s_100mbps"] = false
				}
			}
		}
	}
	return t
}

// Conservative crash debt can exceed the surviving message bytes. The generated
// provider independently seeds retained controls/history; only production audited
// recovery can release this old reservation. No running ledger is edited.
func seedRecoveredAmounts(dir string, p servercfg.Profile, amounts []uint64) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b := append(append([]byte("ITOM-mailstream-profile\x00"), p.Server[:]...), []byte("\x00"+p.User.ID)...)
	h := sha256.Sum256(b)
	identity := "m1-" + hex.EncodeToString(h[:16])
	path := filepath.Join(dir, "mailstream-"+identity+"-c2s.db")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("fixture ledger must not already exist")
	}
	db, err := bolt.Open(path, 0600, nil)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.Update(func(tx *bolt.Tx) error {
		bucket, err := tx.CreateBucket([]byte("mailstream-retention-v1"))
		if err != nil {
			return err
		}
		if err = bucket.Put([]byte("binding"), []byte(identity+"/c2s")); err != nil {
			return err
		}
		for index, account := range p.Accounts {
			name := net.JoinHostPort(strings.ToLower(account.Mail.Host), strconv.Itoa(account.Mail.Port)) + "\x00" + strings.ToLower(account.Mail.Username)
			key := sha256.Sum256([]byte(name))
			if err = bucket.Put([]byte("account/"+hex.EncodeToString(key[:])), binary.BigEndian.AppendUint64(nil, amounts[index])); err != nil {
				return err
			}
		}
		return nil
	})
}
