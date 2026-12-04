//go:build linux && itom_fieldtest

package qualification_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"itom.local/core/tunnel"
	"itom.local/qualification/fieldgate"
)

type wifiScenario struct {
	name, profile string
	upload, down  int
	slow          bool
	uploadDip     bool
	duration      time.Duration
}

type wifiRun struct {
	fieldgate.Result
	Configured int                          `json:"configured_accounts"`
	RTT        fieldgate.RTTReport          `json:"rtt"`
	Probes     []fieldgate.ApplicationProbe `json:"application_probes"`
	Provider   struct {
		Commands map[string]uint64 `json:"commands"`
	}
}

// Use the same binaries as the field qualification runners. Run serially so
// a slow replay and the fast-link control do not alter one another's timing.
func TestFieldWiFi(t *testing.T) {
	bin := t.TempDir()
	provider := buildFixture(t, bin, "provider")
	worker := buildFixture(t, bin, "worker")
	for _, c := range []wifiScenario{
		{name: "slow", profile: "rambler-slow-wifi", upload: 5, down: 4, slow: true, duration: 16 * time.Second},
		{name: "fast", profile: "rambler-home", upload: 500, down: 500, duration: 60 * time.Second},
		{name: "upload_dip", profile: "rambler-home", upload: 500, down: 500, uploadDip: true, duration: 24 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			runWiFi(t, c, provider, worker)
		})
	}
}

func buildFixture(t *testing.T, dir, name string) string {
	t.Helper()
	output := filepath.Join(dir, name)
	cmd := exec.CommandContext(t.Context(), "go", "build", "-mod=readonly", "-trimpath", "-o", output, "./"+name)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", name, err, b)
	}
	return output
}

func runWiFi(t *testing.T, c wifiScenario, provider, worker string) {
	t.Helper()
	dir := t.TempDir()
	if root := os.Getenv("ITOM_FIELDTEST_OUTPUT"); root != "" {
		var err error
		dir, err = os.MkdirTemp(root, c.name+"-")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("fixture results at %s", dir)
	}
	descriptor := filepath.Join(dir, "provider.json")
	state := filepath.Join(dir, "state")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	log, err := os.Create(filepath.Join(dir, "process.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()

	providerCmd := exec.CommandContext(ctx, provider, "-dir", dir, "-accounts", "15",
		"-client-latency-profile", c.profile, "-client-upload-mbps", strconv.Itoa(c.upload), "-client-download-mbps", strconv.Itoa(c.down),
		"-field-service", "rc2-home-service-v1", "-download-fetch-delay", "10ms", "-upload-fetch-delay", "15ms", "-rambler-delete-audit")
	if c.uploadDip {
		providerCmd.Args = append(providerCmd.Args, "-rambler-home-upload-dip")
	}
	providerCmd.Stdout, providerCmd.Stderr = log, log
	if err := providerCmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = providerCmd.Process.Signal(syscall.SIGTERM)
		_ = providerCmd.Wait()
	}()
	root := awaitProvider(t, ctx, descriptor)
	resultPath := filepath.Join(dir, "result.json")
	args := []string{"-provider", descriptor, "-out", resultPath, "-state", state, "-label", "candidate",
		"-frontend", "native-tun", "-active-grant", "8", "-production-grant", "-account-probes", "-encrypted-exit", "-exit-rtt", "20ms",
		"-duration", c.duration.String(), "-streams", "8", "-download-first", "-probe-timeout", "5s", "-idle-probes", "12", "-post-probes", "12"}
	if c.slow {
		args = append(args, "-idle-observe", "9s", "-light-cycles", "1",
			"-timed-speedtest", "-cancel-download-after", c.duration.String(), "-upload-streams", "3",
			"-account-probe-interval", "500ms")
	} else if c.uploadDip {
		args = append(args, "-timed-speedtest", "-cancel-download-after", "10s", "-upload-streams", "8",
			"-account-probe-interval", "500ms")
	} else {
		args = append(args, "-light-cycles", "2", "-duplex")
	}
	work := exec.CommandContext(ctx, worker, args...)
	work.Env = append(os.Environ(), "SSL_CERT_FILE="+root)
	work.Stdout, work.Stderr = log, log
	runErr := work.Run()
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("fixture failed before saving measurements: worker=%v result=%v", runErr, err)
	}
	var r wifiRun
	if err = json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	for name, group := range map[string]map[string]fieldgate.RTTSeries{"application": r.RTT.Application, "same account": r.RTT.AccountPhase} {
		for _, phase := range []string{"idle", "download", "upload", "duplex", "post_load"} {
			if s, ok := group[phase]; ok {
				if d := s.Distribution; d != nil {
					t.Logf("%s %s RTT n=%d failed=%d invalid=%d min/median/p95/max %.1f / %.1f / %.1f / %.1f ms", name, phase,
						d.Count, s.Failures, s.Invalid, d.Min, d.Median, d.P95, d.Max)
				} else {
					t.Logf("%s %s RTT failed=%d invalid=%d", name, phase, s.Failures, s.Invalid)
				}
			}
		}
	}
	if runErr != nil || !r.Success || r.Stage != "complete" {
		t.Fatalf("fixture failed at %s: %v %s", r.Stage, runErr, r.Error)
	}
	if r.Diagnostics.Revision != tunnel.TransportRevision || r.Configured != 15 || len(r.Granted) != 8 || !r.EncryptedExit || r.ExitRTTMS != 20 {
		t.Fatalf("unexpected production path: revision=%s configured=%d grant=%v encrypted=%t exit_ms=%d",
			r.Diagnostics.Revision, r.Configured, r.Granted, r.EncryptedExit, r.ExitRTTMS)
	}
	if len(r.After) != 12 {
		t.Fatalf("post-test HTTPS coverage: %d recovery echoes", len(r.After))
	}
	cycles := 2
	if c.slow {
		cycles = 1
	} else if c.uploadDip {
		cycles = 0
	}
	requireBurstCycles(t, r.Light, cycles)
	var guardDeadline int64
	if c.slow {
		for _, probe := range r.Probes {
			if probe.Phase == "download" {
				// Runtime traces are periodic. Allow two samples after load starts.
				guardDeadline = probe.StartUnixUS/1000 + 4000
				break
			}
		}
		if guardDeadline == 0 {
			t.Fatal("missing timestamp of the first download probe")
		}
	}
	assertWiFiMode(t, dir, guardDeadline, c.uploadDip)
	if c.uploadDip {
		if len(r.Phases) != 2 || r.Phases[0].Name != "download" || r.Phases[1].Name != "upload" ||
			r.Phases[0].TimedOutDownloads != 8 || len(r.Phases[0].Download.First) != 8 || r.Phases[1].CompletedUploads != 8 {
			t.Fatalf("incomplete timed speed-test replay: %+v", r.Phases)
		}
		requireEchoCoverage(t, r, "upload")
		p := r.Phases[1]
		requireGoodput(t, "dip upload", p.Upload, p.Elapsed, 60)
		if len(p.Upload.Rates) < 48 {
			t.Fatal("incomplete upload recovery interval")
		}
		var total float64
		for _, rate := range p.Upload.Rates[38:48] {
			total += rate
		}
		t.Logf("last five seconds of the upload delivered %.2f Mbps", total/10)
		if total/10 < 100 {
			t.Errorf("upload did not recover to 100 Mbps after the scripted dip")
		}
		return
	}
	if c.slow {
		if len(r.Phases) != 2 || r.Phases[0].Name != "download" || r.Phases[1].Name != "upload" {
			t.Fatalf("missing timed download/upload phases: %+v", r.Phases)
		}
		down, up := r.Phases[0], r.Phases[1]
		if down.TimedOutDownloads != 8 || len(down.Download.First) != 8 || up.CompletedUploads != 3 || len(up.Upload.First) != 3 {
			t.Fatalf("timed download / verified upload: %d cancellations, %d downloads started, %d uploads completed",
				down.TimedOutDownloads, len(down.Download.First), up.CompletedUploads)
		}
		requireGoodput(t, "slow download", down.Download, down.Elapsed, 1.5)
		requireGoodput(t, "slow upload", up.Upload, up.Elapsed, 1.0)
		for _, phase := range []string{"download", "upload"} {
			requireEchoCoverage(t, r, phase)
			for name, s := range map[string]fieldgate.RTTSeries{"application": r.RTT.Application[phase], "same account": r.RTT.AccountPhase[phase]} {
				if d := s.Distribution; d != nil && (d.Median > 1000 || d.P95 > 2000) {
					t.Errorf("slow %s %s RTT exceeded survival budget: median %.1f ms, p95 %.1f ms", phase, name, d.Median, d.P95)
				}
			}
		}
		return
	}
	if len(r.Phases) != 1 || r.Phases[0].Name != "duplex" || r.Phases[0].CompletedDownloads != 8 || r.Phases[0].CompletedUploads != 8 {
		t.Fatalf("fast link did not complete the eight-stream duplex workload: %+v", r.Phases)
	}
	if r.Provider.Commands["DATA_SLOT_INVENTORY_OK"] == 0 {
		t.Fatal("fast-link workload missed the Rambler DATA rotation audit")
	}
	p := r.Phases[0]
	requireGoodput(t, "home download", p.Download, p.Elapsed, 150)
	requireGoodput(t, "home upload", p.Upload, p.Elapsed, 150)
	requireEchoCoverage(t, r, "duplex")
	result, transport, err := fieldgate.ReadResult(dir)
	if err != nil {
		t.Fatal(err)
	}
	gate := fieldgate.AssessHomeDuplex(result, transport)
	for _, issue := range gate.Problems {
		t.Errorf("home qualification: %s", issue)
	}
}

func requireBurstCycles(t *testing.T, light []fieldgate.LightPhase, cycles int) {
	t.Helper()
	streamsByRate := map[int]int{100_000: 1, 500_000: 4, 2_000_000: 8}
	pairs := make(map[int]int)
	var burstRTTs, idleRTTs []float64
	for i, phase := range light {
		streams := streamsByRate[phase.Rate]
		if streams == 0 {
			continue
		}
		if phase.Bytes != 3*phase.Rate/8 || phase.Streams != streams || len(phase.App) == 0 || i+1 == len(light) {
			t.Errorf("incomplete low-load burst at %d bit/s", phase.Rate)
			continue
		}
		idle := light[i+1]
		if idle.Rate != 0 || idle.Streams != 0 || idle.Bytes != 0 || len(idle.App) == 0 {
			t.Errorf("missing idle recovery after %d bit/s burst: %+v", phase.Rate, idle)
			continue
		}
		pairs[phase.Rate]++
		burstRTTs = append(burstRTTs, phase.App...)
		idleRTTs = append(idleRTTs, idle.App...)
	}
	for rate := range streamsByRate {
		if pairs[rate] != cycles {
			t.Errorf("low-load burst/idle pairs at %d bit/s: got %d, want %d", rate, pairs[rate], cycles)
		}
	}
	for name, values := range map[string][]float64{"burst": burstRTTs, "between bursts": idleRTTs} {
		if d, err := fieldgate.Summarize(values); err == nil {
			t.Logf("%s application RTT n=%d min/median/p95/max %.1f / %.1f / %.1f / %.1f ms", name, d.Count, d.Min, d.Median, d.P95, d.Max)
		}
	}
}

func requireGoodput(t *testing.T, name string, p fieldgate.Transfer, elapsed, minimum float64) {
	t.Helper()
	rate := float64(p.Bytes) * 8 / elapsed / 1e6
	t.Logf("%s verified goodput %.2f Mbps", name, rate)
	if elapsed <= 0 || rate < minimum {
		t.Errorf("%s verified goodput %.2f Mbps below %.2f Mbps", name, rate, minimum)
	}
}

func requireEchoCoverage(t *testing.T, r wifiRun, phase string) {
	t.Helper()
	for name, s := range map[string]fieldgate.RTTSeries{"application": r.RTT.Application[phase], "same account": r.RTT.AccountPhase[phase]} {
		if s.Distribution == nil || s.Distribution.Count < 8 || s.Failures != 0 || s.Invalid != 0 {
			t.Errorf("%s %s echo coverage %+v", phase, name, s)
		}
	}
	for _, account := range r.Granted {
		s := r.RTT.Accounts[phase][account]
		if s.Distribution == nil || s.Distribution.Count < 2 {
			t.Errorf("%s insufficient same-account probes on %s", phase, account)
		}
	}
}

func awaitProvider(t *testing.T, ctx context.Context, descriptor string) string {
	t.Helper()
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		if raw, err := os.ReadFile(descriptor); err == nil {
			var cfg struct {
				Root string `json:"root"`
			}
			if err := json.Unmarshal(raw, &cfg); err == nil && cfg.Root != "" {
				return cfg.Root
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-timer.C:
			t.Fatal("provider did not publish its TLS descriptor")
		case <-tick.C:
		}
	}
}

func assertWiFiMode(t *testing.T, dir string, guardDeadline int64, desktopDip bool) {
	t.Helper()
	slow := guardDeadline != 0
	var sessions = map[string]bool{}
	for _, side := range []string{"client", "server"} {
		paths, err := filepath.Glob(filepath.Join(dir, "candidate-"+side+"-trace.jsonl*"))
		if err != nil || len(paths) == 0 {
			t.Fatalf("%s carrier trace missing: %v", side, err)
		}
		rows, err := readWiFiTrace(paths)
		if err != nil {
			t.Fatal(err)
		}
		for session := range rows.sessions {
			sessions[session] = true
		}
		if len(rows.sessions) != 1 {
			t.Errorf("%s trace did not record one continuous session: %v", side, rows.sessions)
		}
		if rows.runtime < 3 || (rows.adaptiveAt != 0) != slow {
			t.Errorf("%s mode invalid: %d runtime samples, constrained pacing=%t, want %t", side, rows.runtime, rows.adaptiveAt != 0, slow)
		}
		if slow && (!rows.boundedWorkers || side == "client" && !rows.delayGuard) {
			t.Errorf("%s did not record measured delay guard and reduced DATA concurrency", side)
		}
		if slow && rows.adaptiveAt > guardDeadline {
			t.Errorf("%s entered constrained pacing %d ms after the permitted startup window", side, rows.adaptiveAt-guardDeadline)
		}
		if desktopDip && side == "client" {
			t.Logf("%d desktop queue reductions, smallest flight allowance %d bytes", rows.homeLimits, rows.homeAllowance)
			if rows.homeLimits == 0 || rows.homeAllowance <= 0 || rows.homeAllowance >= 8<<20 {
				t.Error("upload slowdown did not reduce the desktop sender's flight allowance")
			}
		}
	}
	if len(sessions) != 1 {
		t.Errorf("expected a single continuous session at both endpoints: %v", sessions)
	}
}

type wifiTraceEvidence struct {
	sessions                   map[string]bool
	runtime                    int
	adaptiveAt                 int64
	delayGuard, boundedWorkers bool
	homeLimits                 uint64
	homeAllowance              int
}

func readWiFiTrace(paths []string) (wifiTraceEvidence, error) {
	out := wifiTraceEvidence{sessions: make(map[string]bool)}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return out, err
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64<<10), 8<<20)
		for scanner.Scan() {
			var row struct {
				Event       string
				SampledAtMS int64
				Metrics     *struct {
					Session     string `json:"session"`
					BulkWorkers int    `json:"bulk_worker_limit"`
				}
				Session json.RawMessage
			}
			if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
				f.Close()
				return out, fmt.Errorf("%s: %w", path, err)
			}
			if m := row.Metrics; m != nil && m.Session != "" {
				out.sessions[m.Session] = true
				out.boundedWorkers = out.boundedWorkers || m.BulkWorkers > 0 && m.BulkWorkers <= 4
			}
			if row.Event == "runtime" || row.Event == "client_runtime" {
				var s *struct {
					Mobile        bool   `json:"mobile_pacing"`
					Guard         bool   `json:"constrained_by_delay"`
					HomeLimits    uint64 `json:"home_queue_limits"`
					DeliveryLimit int    `json:"delivery_window_bytes"`
				}
				if err := json.Unmarshal(row.Session, &s); err == nil && s != nil {
					out.runtime++
					if s.Mobile && (out.adaptiveAt == 0 || row.SampledAtMS < out.adaptiveAt) {
						out.adaptiveAt = row.SampledAtMS
					}
					out.delayGuard = out.delayGuard || s.Guard
					if s.HomeLimits > 0 && !s.Mobile && s.DeliveryLimit > 0 && (out.homeAllowance == 0 || s.DeliveryLimit < out.homeAllowance) {
						out.homeAllowance = s.DeliveryLimit
					}
					out.homeLimits = max(out.homeLimits, s.HomeLimits)
				}
			}
		}
		err = scanner.Err()
		f.Close()
		if err != nil {
			return out, err
		}
	}
	return out, nil
}
