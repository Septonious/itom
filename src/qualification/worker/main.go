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
		Stats() tunnel.Stats
	Open(context.Context, wire.Connect) (socks.Stream, netip.AddrPort, error)
}

type providerConfig struct {
	ClientPort         int `json:"client_port"`
	ServerPort         int `json:"server_port"`
	Root, Key, Metrics string
	Accounts           int
}
type clock struct {
	mu              sync.Mutex
	start           time.Time
	buckets         []uint64
	total           uint64
	last, sendUntil time.Time
	maxGap          time.Duration
}

func (c *clock) add(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.noteGap(now)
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
	return map[string]any{"verified_bytes": c.total, "half_second_mbps": rates, "max_receiver_gap_after_ramp_ms": float64(c.maxGap.Microseconds()) / 1000}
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
	ElapsedUS int64 `json:"elapsed_us"`
	RTTMS   float64 `json:"rtt_ms"`
	Error   string  `json:"error,omitempty"`
 Scope byte `json:"scope"`
 Token uint64 `json:"token"`
}

type result struct {
	CellularEchoTimeouts []cellularEchoTimeout `json:"cellular_echo_timeouts,omitempty"`
	PacketTrain map[string][]float64 `json:"packet_train,omitempty"`
	ChurnMS []float64 `json:"churn_ms,omitempty"`
	RecoveryCompletedBeforePhase int      `json:"recovery_completed_before_phase,omitempty"`
	InitialRecoveredClientBytes  int64    `json:"initial_recovered_client_bytes,omitempty"`
	Inventory                    int      `json:"configured_accounts"`
	EncryptedExit                bool     `json:"encrypted_exit"`
	ExitRTTMS                    int      `json:"exit_rtt_ms,omitempty"`
	Granted                      []string `json:"granted_accounts"`
	Version                      string   `json:"version"`
	Success                      bool     `json:"success"`
	Stage                        string   `json:"stage"`
	Error                        string   `json:"error,omitempty"`
	ControlReadiness             *controlReadiness `json:"control_readiness,omitempty"`
	StartupMS                    int64    `json:"startup_ms"`
	ClientStartMS                int64    `json:"client_start_ms"`
	IdleMS, LoadedMS, AfterMS    []float64
	Phases                       []map[string]any
	Provider                     any
	Diagnostics                  json.RawMessage `json:"diagnostics,omitempty"`
	Light                        []lightPhase    `json:"light,omitempty"`
	AccountSamples []accountSample `json:"account_samples,omitempty"`
 AdaptiveSamples []accountSample `json:"adaptive_samples,omitempty"`
 FixtureDNS map[string]any `json:"fixture_dns,omitempty"`
 PathProbeCapture string `json:"path_probe_capture,omitempty"`
 PathProbeDropped uint64 `json:"path_probe_dropped"`
 PathProbeSkippedAdaptive uint64 `json:"path_probe_skipped_adaptive"`
 PathProbeSkippedPinned uint64 `json:"path_probe_skipped_pinned"`
	Targets                      map[string]bool `json:"targets"`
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
	cellular := flag.Bool("cellular", false, "set the Android cellular bearer before attaching the native TUN")
	fixedFile := flag.Bool("fixed-file", false, "send exactly 512 KiB on each HTTPS stream and verify every byte")
	const fileBytes = 512 << 10
	frontend := flag.String("frontend", "direct", "direct or actual native TUN application path")
	probeTimeout := flag.Duration("probe-timeout", 3*time.Second, "application echo deadline; 30s only in abrupt rate-collapse recovery model")
	duration := flag.Duration("duration", 12*time.Second, "application send duration per phase")
	rc6Retention := flag.Bool("rc6-retention", false, "seed the RC6 session-ready server reservations in the generated fixture")
	recoveredVector := flag.String("recovered-client-bytes", "", "generated fixture only: exact per-account conservative crash debts")
	fieldMix := flag.Bool("field-mix", false, "overlap TLS opens, fragmented ramp and six independent UDP flows")
	packets := flag.Bool("packet-train", false, "add timed 40/20 pps native UDP echo trains")
	churn := flag.Bool("churn", false, "four waves of eight additional TLS sessions around download")
	downloadFirst := flag.Bool("download-first", false, "match download/upload speedtest ordering")
	recoveredMiB := flag.Int("recovered-client-mib", 0, "conservative crash-retention debt per client account, seeded only in generated fixture state")
	cycles := flag.Int("cycles", 1, "complete speedtests in the same VPN session")
	streams := flag.Int("streams", 1, "simultaneous streams per direction")
	uploadStreams := flag.Int("upload-streams", 0, "optional independent upload stream count")
	cellularCycle := flag.Bool("cellular-cycle-diagnostic-only", false, "record loaded echo deadlines and finish the bounded four-account cellular transfers; deadline failures remain failures")
	timedSpeedtest := flag.Bool("timed-speedtest", false, "record expected deadline-aborted download requests, including pending headers")
	duplex := flag.Bool("duplex", false, "simultaneous upload and download")
	cancelDownload := flag.Duration("cancel-download-after", 0, "simulate a timed speedtest abandoning its download, then verify a new HTTPS connection")
	idleObserve := flag.Duration("idle-observe", 0, "minimum observation time before load")
	idleProbes := flag.Int("idle-probes", 20, "small HTTPS messages before load")
	postProbes := flag.Int("post-probes", 12, "small HTTPS messages after load")
	cpu := flag.String("cpu", "", "CPU profile")
	minimumReadyAccounts := flag.Int("minimum-ready-accounts", 0, "explicit degraded fixture only: minimum ready account roles before transferring")
	lightCycles := flag.Int("light-cycles", 0, "cycles of simultaneous TCP opens, bidirectional bursts and true application idle")
	activeGrant := flag.Int("active-grant", 0, "number of provisioned accounts in the fixed qualification grant; zero uses all")
	waitReaders := flag.Bool("wait-control-readers", false, "wait for all standing server readers before paired trial")
	productionGrant := flag.Bool("production-grant", false, "exercise production grant negotiation with the complete profile")
 accountCeiling := flag.Int("account-ceiling", 0, "authenticated maximum allocated accounts; zero permits adaptive borrowing")
	encryptedExit := flag.Bool("encrypted-exit", false, "use authenticated TLS foreign-exit fixture")
	exitRTTMS := flag.Int("exit-rtt-ms", 0, "added round trip on the local TLS relay")
	accountProbes := flag.Bool("account-probes", false, "capture the existing production adaptive and same-account mail-to-exit probes")
 dnsMode := flag.String("fixture-dns-mode", "off", "local generated DNS only: off, healthy, slow, outage, parallel")
 dnsRTT := flag.Duration("fixture-dns-rtt", 6*time.Millisecond, "independent local DNS propagation RTT")
	flag.Parse()
	if *cellularCycle && (!*cellular || !*timedSpeedtest || *probeTimeout != 3*time.Second || *cancelDownload != *duration ||
		*cycles != 1 || *duplex || *productionGrant || *activeGrant != 4 || *fixedFile || *lightCycles != 0 ||
		*streams != 8 || *uploadStreams != 0 || !*downloadFirst || *packets || *churn ||
		*recoveredVector != "" || *recoveredMiB != 0 || *accountCeiling != 0 || *dnsMode != "off") {
		return errors.New("cellular cycle diagnostic requires the four-account timed cellular workload")
	}
	if *exitRTTMS < 0 || *exitRTTMS > 500 || *exitRTTMS != 0 && !*encryptedExit {
		return errors.New("exit RTT requires an encrypted exit and a delay from 0 to 500 ms")
	}
	if *fieldMix && !*packets { return errors.New("field mix requires packet train") }
	if *packets && (!*churn || (!*encryptedExit && !*fieldMix) || *frontend != "native-tun" || *duration != 15*time.Second) {
		return errors.New("packet train requires the 15 second native paired churn fixture")
	}
	if *churn && (*duplex || !*downloadFirst || *cycles != 1) {
		return errors.New("churn requires one download-first cycle")
	}
	if *lightCycles < 0 || *lightCycles > 5 {
		return errors.New("invalid light workload cycle count")
	}
	if *cellular && *frontend != "native-tun" || *fixedFile && (*timedSpeedtest || *cancelDownload != 0 || *fieldMix || *duplex) {
		return errors.New("invalid cellular or file fixture")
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
	r := result{Version: *label, Stage: "configuration", EncryptedExit: *encryptedExit, ExitRTTMS: *exitRTTMS}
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
			_ = json.NewDecoder(response.Body).Decode(&r.Provider)
		}
	}()
	// Captured replays request an extra observation window before load.
	// Keep it out of the default run budget, including the final probe drain.
	budget := time.Duration(*lightCycles)*75*time.Second + 2*(*duration)*time.Duration(*cycles) + 90*time.Second + *idleObserve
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
				up.add(n)
			}
			if e == io.EOF {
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
		if *fieldMix {
			// Stress the small-record backlog only during ramp. Preserve
			// the same byte sequence and unpaced steady-state sender.
			for range 32 {
				fill(buffer[:1400], offset)
				n, e := w.Write(buffer[:1400])
				if e != nil { return }
				offset += uint64(n)
				w.(http.Flusher).Flush()
				time.Sleep(time.Millisecond)
			}
		}
		for (*fixedFile && offset < fileBytes) || (!*fixedFile && time.Now().Before(stop)) {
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
	dnsFixture, err := newFixtureDNS(ctx, &cfg, *dnsMode, *dnsRTT)
 if err != nil {return err}
 defer dnsFixture.Close()
 defer func(){r.FixtureDNS=dnsFixture.evidence()}()
 cfg.DiagnosticsMode = "on"
	cfg.Transport = servercfg.Transport{AccountSessions: 10, EndpointConnections: 128, LoginParallelism: 4, Participants: 1}
	r.Inventory = p.Accounts
	grant := *activeGrant
	if grant == 0 {
		grant = p.Accounts
	}
	if grant < 1 || grant > p.Accounts {
		return errors.New("invalid fixed account grant")
	}
	if *accountCeiling != 0 && (!*productionGrant || *accountCeiling < grant || *accountCeiling > p.Accounts) {
  return errors.New("account ceiling requires production grant and cannot be below initial entitlement")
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
	var packetTarget string
	var packetPort uint16
	if *packets {
		sock, err := packetEcho()
		if err != nil {
			return err
		}
		defer sock.Close()
		packetTarget = sock.LocalAddr().String()
		packetPort = uint16(sock.LocalAddr().(*net.UDPAddr).Port)
		r.PacketTrain = make(map[string][]float64)
	}
	if *rc6Retention {
		if *label != "candidate" || !*productionGrant || len(cfg.Accounts) != 15 {
			return errors.New("RC6 retention requires a generated fifteen-account candidate")
		}
		serverProfile := servercfg.Profile{Server: cfg.Server, User: user, Accounts: cfg.Accounts}
		if err = seedRecoveredAmounts(filepath.Join(*state, "server"), serverProfile, rc6Recovered[:], "s2c"); err != nil {
			return err
		}
	}
	serverDone := make(chan error, 1)
	go func() {
		defer close(serverDone)
		serverDone <- serveFixture(ctx, cfg, filepath.Join(*state, "server"), listener.Addr().String(), echo.Addr().String(), packetTarget, *encryptedExit, time.Duration(*exitRTTMS)*time.Millisecond)
	}()
	defer func() {
		cancel()
		select {
		case <-serverDone:
		case <-time.After(5 * time.Second):
		}
	}()
	profile := servercfg.Profile{MaximumAllocatedAccounts: *accountCeiling, DNS: cfg.DNSProfile(), Schema: 1, Kind: "itom-imap-probe", Server: cfg.Server, Provider: cfg.Provider, User: user, Accounts: append([]servercfg.Account(nil), cfg.Accounts...), Transport: cfg.Transport}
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
		clientDir := filepath.Join(*state, "client")
		if *frontend != "direct" {
			clientDir = filepath.Join(clientDir, "transport")
		}
		if err = seedRecoveredAmounts(clientDir, profile, recoveredAmounts, "c2s"); err != nil {
			return err
		}
		for _, amount := range recoveredAmounts {
			r.InitialRecoveredClientBytes += int64(amount)
		}
	}
	deadline := time.Now().Add(45 * time.Second)
	if *waitReaders {
		if !*productionGrant || configured != 15 || *accountCeiling != 8 {
			return errors.New("paired readiness requires full-profile eight-account admission")
		}
		r.Stage = "server_readers"
		r.ControlReadiness = &controlReadiness{}
		waitCtx, stop := context.WithDeadline(ctx, deadline)
		err = r.ControlReadiness.wait(waitCtx, p.Metrics, serverDone, configured)
		stop()
		if err != nil {
			return err
		}
	}
	r.Stage = "startup"
	started := time.Now()
	client, err := startPerformanceClient(ctx, profile, filepath.Join(*state, "client"), *frontend, *packets, *cellular)
	if err != nil {
		return err
	}
	r.ClientStartMS = time.Since(started).Milliseconds()
	defer client.Close()
	// Snapshot after probe settlement and before either session purges its files.
	defer func() {
		captureErr := snapshotTraces(*state, filepath.Dir(*out), *label, *frontend)
		if *idleObserve > 0 && r.Success {
			if e := errors.Join(ctx.Err(), captureErr); e != nil {
				r.Success, r.Stage, r.Targets = false, "trace_capture", nil
				err = errors.Join(err, e)
			}
		}
	}()
	defer func() { r.Diagnostics = json.RawMessage(client.Diagnostics()) }()
	window := 45 * time.Second
	if *waitReaders {
		window = time.Until(deadline)
		if window <= 0 {
			return errors.New("paired readiness timed out")
		}
	}
	ready := time.NewTimer(window)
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
            Client struct { MaximumAllocatedAccounts int }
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
        if *accountCeiling != 0 && diag.Client.MaximumAllocatedAccounts != *accountCeiling {
            return fmt.Errorf("negotiated ceiling mismatch: got %d want %d",diag.Client.MaximumAllocatedAccounts,*accountCeiling)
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
	// Read the actual production scheduler, rather than issuing a competing
	// stream of legacy RU-only probes. Existing TLS echo remains independent.
	var phaseMarks []pathPhaseMark
	probePhase := func(name string) {
		dnsFixture.phase(name)
		mark := pathPhaseMark{name: name, at: time.Now().UnixMicro()}
		// Attribute adaptive samples to individual light intervals. The pinned
		// sweep takes four seconds, so retain its coverage across repetitions.
		if *lightCycles > 1 && (strings.HasPrefix(name, "burst_") || strings.HasPrefix(name, "idle_after_")) {
			mark.adaptive = fmt.Sprintf("%d_%s", len(r.Light)+1, name)
		}
		phaseMarks = append(phaseMarks, mark)
	}
	probePhase("idle")
	var capture pathCaptureClient
	if *accountProbes {
		var ok bool
		capture,ok=client.(pathCaptureClient)
		if !ok || !capture.BeginPathProbeCapture() {return errors.New("production mail-to-exit probe capture unavailable")}
		defer func(){
			// No extra probes are sent. Permit the existing bounded two-second
			// deadlines to complete; attribute by launch time, not completion.
			cutoff:=time.Now().UnixMicro()
			if ctx.Err()==nil {
				timer:=time.NewTimer(2250*time.Millisecond)
				select {case <-ctx.Done():case <-timer.C:}
				timer.Stop()
			}
			if e:=collectPathEvidence(capture.EndPathProbeCapture(),phaseMarks,cutoff,started,&r);e!=nil {
				err=errors.Join(err,e);r.Success=false
			}
			if r.Success {r.Targets=targets(r)}
		}()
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
	openChat := func(call context.Context) (*tls.Conn, error) {
		raw, e := open(call, uint16(echo.Addr().(*net.TCPAddr).Port))
		if e != nil {return nil, e}
		conn := tls.Client(raw, &tls.Config{ServerName: "fixture.example", RootCAs: roots, MinVersion: tls.VersionTLS12})
		if e := conn.HandshakeContext(call); e != nil {
			raw.Close()
			return nil, e
		}
		return conn, nil
	}
	chat, err := openChat(ctx)
	if err != nil {return err}
	defer func(){if chat != nil {_ = chat.Close()}}()
	// At most one replacement across both transfers and recovery. No retry
	// during a failed phase, and no late reply can confirm a new measurement.
	replacedChat := false
	restoreChat := func() error {
		if chat != nil {return nil}
		if replacedChat { return errors.New("cellular echo replacement exhausted") }
		replacedChat = true
		call, stop := context.WithTimeout(ctx, *probeTimeout)
		defer stop()
		var e error
		chat, e = openChat(call)
		return e
	}
	ping := func() (float64, error) {
		_ = chat.SetDeadline(time.Now().Add(*probeTimeout))
		start := time.Now()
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
		response, e := (&http.Client{Timeout: 2 * time.Second}).Get(strings.TrimSuffix(p.Metrics, "/metrics") + "/phase?name=" + r.Stage + "&grant=" + strings.Join(r.Granted, ","))
		if e != nil {
			return e
		}
		response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("provider phase rejected: %d", response.StatusCode)
		}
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
		time.Sleep(250 * time.Millisecond)
	}
	var closeWaves func()
	var overlap func() error
	if *lightCycles > 0 || *churn {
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
		if *fieldMix {
			overlap = func() error {
				release, times, err := openWaves(ctx, dial)
				closeWaves, r.ChurnMS = release, times
				return err
			}
			defer func(){ if closeWaves != nil {closeWaves()} }()
		} else if *churn {
			r.Stage = "opening_waves"
			probePhase(r.Stage)
			closeWaves, r.ChurnMS, err = openWaves(ctx, dial)
			if err != nil {
				return err
			}
			defer closeWaves()
		}
		if err = lightWorkload(ctx, *lightCycles, dial, ping, func(s string) { r.Stage = s; probePhase(s) }, &r.Light); err != nil {
			return err
		}
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: false, MaxConnsPerHost: 2*(*streams) + 4, MaxIdleConnsPerHost: 2*(*streams) + 4, DialContext: func(call context.Context, _, _ string) (net.Conn, error) {
		return open(call, uint16(listener.Addr().(*net.TCPAddr).Port))
	}}
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, Timeout: *duration + 30*time.Second}
	phase := func(upload, download bool) (phaseErr error) {
		name := "upload"
		if !upload {
			name = "download"
		}
		if upload && download {
			name = "duplex"
		}
		r.Stage = name
		if chat == nil {
			if e := restoreChat(); e != nil { return fmt.Errorf("replacement loaded echo: %w", e) }
		}
		probePhase(name)
		if e := mark(); e != nil {
			return e
		}
		if *packets {
			finish, e := startTrain(ctx, client.(*nativePerformanceClient), packetPort, download, *fieldMix)
			if e != nil {
				return e
			}
			defer func() {
				samples, e := finish()
				r.PacketTrain[name] = samples
				phaseErr = errors.Join(phaseErr, e)
			}()
		}
		if download && overlap != nil {
			opened := make(chan error, 1)
			go func() { opened <- overlap() }()
			defer func(){ phaseErr = errors.Join(phaseErr, <-opened) }()
		}
		loadedStart := len(r.LoadedMS)
		begin := time.Now()
		up.mu.Lock()
		up.start = begin
		up.buckets = nil
		up.total = 0
		up.last, up.sendUntil, up.maxGap = time.Time{}, time.Time{}, 0
		if upload {
			up.sendUntil = begin.Add(*duration)
		}
		up.mu.Unlock()
		down.mu.Lock()
		down.start = begin
		down.buckets = nil
		down.total = 0
		down.last, down.sendUntil, down.maxGap = time.Time{}, time.Time{}, 0
		if download {
			down.sendUntil = begin.Add(*duration)
		}
		down.mu.Unlock()
		streamCount := *streams
		if upload && !download && *uploadStreams > 0 {
			streamCount = *uploadStreams
		}
		var abortedDownloads, completedDownloads atomic.Int64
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
						defer func() { sent <- offset }()
						for (*fixedFile && offset < fileBytes) || (!*fixedFile && time.Since(begin) < *duration) {
							fill(buffer, offset)
							n, e := writer.Write(buffer)
							offset += uint64(n)
							if e != nil {
								return
							}
						}
						writer.Close()
					}()
					response, e := httpClient.Post("https://fixture.example/upload", "application/octet-stream", reader)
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
					if count := <-sent; received != count || (*fixedFile && count != fileBytes) {
						errs <- fmt.Errorf("upload truncation: received %d sent %d", received, count)
					}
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
							down.add(n)
						}
						if e == io.EOF {
							if *fixedFile && offset != fileBytes {
								errs <- fmt.Errorf("download size %d, want %d", offset, fileBytes)
								return
							}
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
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		ticks := tick.C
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
				r.Phases = append(r.Phases, map[string]any{"name": name, "streams": streamCount, "deadline_aborted_downloads": abortedDownloads.Load(), "completed_downloads": completedDownloads.Load(), "elapsed_seconds": elapsed, "phase_started_ms":begin.UnixMilli(), "phase_completed_ms":completed.UnixMilli(), "loaded_ms": append([]float64(nil), r.LoadedMS[loadedStart:]...), "send_seconds": duration.Seconds(), "upload": ur, "download": dr, "success": joined == nil})
				return joined
			case <-ticks:
				attempt := time.Now()
				ms, e := ping()
				if e != nil {
					if cellularDeadline(*cellularCycle, ctx, e, time.Since(attempt)) {
						r.CellularEchoTimeouts = append(r.CellularEchoTimeouts, cellularEchoTimeout{
							Phase: name, StartedAfterMS: attempt.Sub(begin).Milliseconds(), ElapsedMS: time.Since(attempt).Milliseconds(),
						})
						tick.Stop()
						ticks = nil
						_ = chat.NetConn().Close()
						chat = nil
						continue
					}
					if file, openErr := os.Create(filepath.Join(filepath.Dir(*out), *label+"-failure-goroutines.txt")); openErr == nil {
						_ = pprof.Lookup("goroutine").WriteTo(file, 2)
						file.Close()
					}
					return fmt.Errorf("loaded ping: %w", e)
				}
				r.LoadedMS = append(r.LoadedMS, ms)
			}
		}
	}
	for cycle := 0; cycle < *cycles; cycle++ {
		transport.CloseIdleConnections() // Each speedtest opens fresh TLS.
		if *duplex {
			err = phase(true, true)
		} else {
			if *downloadFirst {
				if err = phase(false, true); err == nil {
				if closeWaves != nil {
					closeWaves()
				}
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
	probePhase("post_load")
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
	if chat == nil && !replacedChat {
		if e := restoreChat(); e != nil { return fmt.Errorf("replacement recovery echo: %w", e) }
	}
	for i := 0; chat != nil && i < *postProbes; i++ {
		if i>0 {time.Sleep(250*time.Millisecond)}
		ms, e := ping()
		if e != nil {
			return e
		}
		r.AfterMS = append(r.AfterMS, ms)
	}
	response, e := http.Get(p.Metrics)
	if e == nil {
		defer response.Body.Close()
		_ = json.NewDecoder(response.Body).Decode(&r.Provider)
	}
	r.Stage = "complete"
	if len(r.CellularEchoTimeouts) != 0 {
		return errors.New("cellular diagnostic observed loaded echo deadline")
	}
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
	if r.PathProbeCapture != "" {
		for _, s := range append(append([]accountSample(nil), r.AdaptiveSamples...), r.AccountSamples...) {
			key, limit := "idle_and_light_rtt", 300.0
			if s.Phase=="download" || s.Phase=="upload" || s.Phase=="duplex" {key,limit="loaded_rtt",2000}
			if s.Error!="" || s.RTTMS<=0 || s.RTTMS>limit {t[key]=false}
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

// Only anonymous byte counts from the server session_ready row. The
// underlying old messages are unknown and are not fabricated here.
var rc6Recovered = [...]uint64{
	6967405, 3719915, 7177577, 5004490, 4603066, 5258672, 5256068, 5722236,
	17783416, 83023, 101514, 353371, 2734, 1381, 0,
}

// Conservative crash debt can exceed the surviving message bytes. The generated
// provider independently seeds retained controls/history; only production audited
// recovery can release this old reservation. No running ledger is edited.
func seedRecoveredAmounts(dir string, p servercfg.Profile, amounts []uint64, direction string) error {
	if len(amounts) != len(p.Accounts) || (direction != "s2c" && direction != "c2s") {
		return errors.New("invalid generated retention fixture")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// The RC2–RC7 harness targets the recovery-v1 layout. Seeding the
	// previous namespace silently tests a clean store instead.
	b := append(append([]byte("ITOM-mailstream-profile-recovery-v1\x00"), p.Server[:]...), []byte("\x00"+p.User.ID)...)
	h := sha256.Sum256(b)
	identity := "m1-" + hex.EncodeToString(h[:16])
	path := filepath.Join(dir, "mailstream-"+identity+"-"+direction+".db")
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
		if err = bucket.Put([]byte("binding"), []byte(identity+"/"+direction)); err != nil {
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
