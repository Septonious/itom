package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"io"
	"math"
	"net"
	"slices"
	"time"

	"itom.local/core/servercfg"
	"itom.local/mailstream"
)

const (
	mailProviderTestDuration = 7 * time.Minute
	mailProviderAttemptTime  = 8 * time.Second
	mailProviderRounds       = 3
	mailProviderBytes        = 32 << 20 // application bytes per direction, including startup integrity
)

var errMailProviderMismatch = errors.New("synthetic echo mismatch")

type MailProviderTestReport struct {
	State                     string                       `json:"state"`
	MatrixOrder               string                       `json:"matrix_order"`
	Stage                     string                       `json:"stage"`
	Error                     string                       `json:"error"`
	CompletedCases            int                          `json:"completed_cases"`
	TotalCases                int                          `json:"total_cases"`
	VerifiedCases             int                          `json:"verified_cases"`
	FullCoverage              bool                         `json:"full_coverage"`
	FailedCases               int                          `json:"failed_cases"`
	SkippedCases              int                          `json:"skipped_cases"`
	ElapsedMS                 int64                        `json:"elapsed_ms"`
	TimeLimitMS               int64                        `json:"time_limit_ms"`
	ByteLimitPerDirection     int                          `json:"byte_limit_per_direction"`
	VerifiedBytesPerDirection int                          `json:"verified_bytes_per_direction"`
	Accounts                  int                          `json:"accounts"`
	Cases                     []MailProviderTestCase       `json:"cases"`
	Lines                     []MailProviderTestLine       `json:"lines"`
	Recommendations           []MailProviderRecommendation `json:"recommendations"`
}

type MailProviderTestCase struct {
	PayloadBytes     int            `json:"payload_bytes"`
	SpacingMS        int64          `json:"spacing_ms"`
	Parallelism      int            `json:"parallelism"`
	Connection       string         `json:"connection"`
	Planned          int            `json:"planned"`
	Attempts         int            `json:"attempts"`
	Verified         int            `json:"verified"`
	Errors           int            `json:"errors"`
	FailureCounts    map[string]int `json:"failure_counts"`
	EchoMinMS        float64        `json:"echo_min_ms"`
	EchoMaxMS        float64        `json:"echo_max_ms"`
	EchoP50MS        float64        `json:"echo_p50_ms"`
	EchoP95MS        float64        `json:"echo_p95_ms"`
	OpenSamples      int            `json:"open_samples"`
	OpenMinMS        float64        `json:"open_min_ms"`
	OpenMaxMS        float64        `json:"open_max_ms"`
	OpenP50MS        float64        `json:"open_p50_ms"`
	OpenP95MS        float64        `json:"open_p95_ms"`
	TransactionMinMS float64        `json:"transaction_min_ms"`
	TransactionMaxMS float64        `json:"transaction_max_ms"`
	TransactionP50MS float64        `json:"transaction_p50_ms"`
	TransactionP95MS float64        `json:"transaction_p95_ms"`
	GoodputBPS       int64          `json:"goodput_bps"`
	ElapsedMS        int64          `json:"elapsed_ms"`
	MailProviderCaseObservation
}

type MailProviderTestLine struct {
	Slot                int    `json:"slot"`
	Allocated           bool   `json:"allocated"`
	Ready               bool   `json:"ready"`
	IMAPLatencyMS       int64  `json:"imap_latency_ms"`
	IMAPLatencyFresh    bool   `json:"imap_latency_fresh"`
	AppendCompletionMS  int64  `json:"append_completion_ms"`
	DataAppends         uint64 `json:"data_appends"`
	ControlAppends      uint64 `json:"control_appends"`
	DataMIMEBytes       uint64 `json:"data_mime_bytes"`
	ControlMIMEBytes    uint64 `json:"control_mime_bytes"`
	WriterReconnects    uint64 `json:"writer_reconnects"`
	ControlReconnects   uint64 `json:"control_reconnects"`
	EmptyControlFetches uint64 `json:"empty_control_fetches"`
	ControlBackpressure bool   `json:"control_backpressure"`
	StoragePressure     bool   `json:"storage_pressure"`
}

type MailProviderRecommendation struct {
	PayloadBytes     int `json:"payload_bytes"`
	LatencyCaseIndex int `json:"latency_case_index"`
	GoodputCaseIndex int `json:"goodput_case_index"`
}

type mailProviderCell struct {
	size, parallel int
	spacing        time.Duration
	reuse          bool
}

func mailProviderGrid() []mailProviderCell {
	sizes := []int{64, 4096, 4097, mailstream.StreamCopySize, 64 << 10, 256 << 10}
	var settings []mailProviderCell
	for _, spacing := range []time.Duration{0, 100 * time.Millisecond} {
		for _, parallel := range []int{1, 2, 4} {
			for _, reuse := range []bool{false, true} {
				settings = append(settings, mailProviderCell{parallel: parallel, spacing: spacing, reuse: reuse})
			}
		}
	}
	// Each pass covers every payload size and rotates its position. Settings
	// are staggered so an interrupted run samples more of the declared matrix.
	cells := make([]mailProviderCell, 0, len(settings)*len(sizes))
	for pass := range settings {
		for offset := range sizes {
			sizeIndex := (pass + offset) % len(sizes)
			cell := settings[(pass+5*sizeIndex)%len(settings)]
			cell.size = sizes[sizeIndex]
			cells = append(cells, cell)
		}
	}
	return cells
}

func NewMailProviderTestReport() MailProviderTestReport {
	return MailProviderTestReport{
		State: "ready", MatrixOrder: "rotating-size-v1", TotalCases: len(mailProviderGrid()), TimeLimitMS: mailProviderTestDuration.Milliseconds(),
		ByteLimitPerDirection: mailProviderBytes, Cases: []MailProviderTestCase{}, Lines: []MailProviderTestLine{},
		Recommendations: []MailProviderRecommendation{},
	}
}

// ValidateMailProviderTestProfile performs the normal profile validation without
// opening sockets or creating a ledger. The test only uses the mail account plan.
func ValidateMailProviderTestProfile(p servercfg.Profile) error {
	if len(p.Accounts) < 2 {
		return servercfg.ErrConfig
	}
	p.DNS = nil
	_, key, err := profileAccounts(p, nil, nil)
	clear(key)
	return err
}

// RunMailProviderTest owns one capped mail session through cleanup. Only the
// verified ingress-local echo is reachable from its synthetic stream opener.
func RunMailProviderTest(ctx context.Context, p servercfg.Profile, dir string, dial Dial, update func(MailProviderTestReport)) {
	runMailProviderTest(ctx, p, dir, dial, nil, update)
}

func runMailProviderTest(ctx context.Context, p servercfg.Profile, dir string, dial Dial, tlsConfig *tls.Config, update func(MailProviderTestReport)) {
	report := NewMailProviderTestReport()
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, mailProviderTestDuration)
	defer cancel()
	publish := func() {
		report.ElapsedMS = time.Since(started).Milliseconds()
		if update != nil {
			update(report)
		}
	}
	if ctx.Err() != nil {
		report.State, report.Error = mailProviderTerminal(ctx, "")
		report.SkippedCases = report.TotalCases
		publish()
		return
	}
	if err := ValidateMailProviderTestProfile(p); err != nil {
		report.State, report.Error = "failed", "invalid_profile"
		report.SkippedCases = report.TotalCases
		publish()
		return
	}
	p.DNS = nil
	report.State = "starting"
	publish()
	client, err := StartClientWithOptions(ctx, p, dir, dial, ClientOptions{
		mailProviderTest: true, Distribution: FieldBuild, TLSConfig: tlsConfig,
		Progress: func(p StartupProgress) {
			report.Stage = p.Stage
			publish()
		},
	})
	if err != nil {
		report.State, report.Error = mailProviderTerminal(ctx, "startup_failed")
		report.SkippedCases = report.TotalCases
		publish()
		return
	}
	report.State = "testing"
	report.Stage = "matrix"
	report.Accounts, report.Lines = mailProviderLines(client.link.Snapshot())
	publish()
	// The startup proof counts against the byte limit. Each cell reserves all
	// planned bytes including any attempts that time out after partial writes.
	reserved := 16 << 10
	open := func(ctx context.Context) (net.Conn, error) {
		return client.session.OpenTCP(ctx, net.JoinHostPort(pathHost, "1"))
	}
	stopReason := ""
	for _, cell := range mailProviderGrid() {
		if ctx.Err() != nil {
			break
		}
		if reserved+cell.size*cell.parallel*mailProviderRounds > mailProviderBytes {
			stopReason = "byte_limit"
			break
		}
		reserved += cell.size * cell.parallel * mailProviderRounds
		beforeMail, beforeSession := client.link.Snapshot(), client.session.Snapshot()
		result := runMailProviderCell(ctx, cell, open)
		result.MailProviderCaseObservation = observeMailProviderCase(beforeMail, client.link.Snapshot(), beforeSession, client.session.Snapshot())
		report.Cases = append(report.Cases, result)
		report.CompletedCases++
		report.VerifiedBytesPerDirection += result.PayloadBytes * result.Verified
		if verifiedMailProviderCase(result) {
			report.VerifiedCases++
		} else {
			report.FailedCases++
		}
		publish()
		if result.FailureCounts["integrity"] != 0 {
			stopReason = "integrity"
			break
		}
		if err := client.session.Err(); err != nil && ctx.Err() == nil {
			stopReason = "session_unavailable"
			break
		}
	}
	report.Accounts, report.Lines = mailProviderLines(client.link.Snapshot())
	report.SkippedCases = report.TotalCases - report.CompletedCases
	stopReason = mailProviderAfterClose(stopReason, client.Close())
	if stopReason == "" && report.VerifiedCases == 0 {
		stopReason = "no_verified_cases"
	}
	report.State, report.Error = mailProviderTerminal(ctx, stopReason)
	report.Recommendations, report.FullCoverage = mailProviderRecommendations(report)
	report.Stage = "finished"
	publish()
}

func mailProviderAfterClose(reason string, closeErr error) string {
	if closeErr != nil && reason != "integrity" {
		return "session_cleanup_failed"
	}
	return reason
}

func mailProviderTerminal(ctx context.Context, code string) (state, reason string) {
	switch {
	case code == "integrity" || code == "session_cleanup_failed" || code == "session_unavailable":
		return "failed", code
	case errors.Is(ctx.Err(), context.Canceled):
		return "cancelled", "cancelled"
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "failed", "time_limit"
	case code != "":
		return "failed", code
	default:
		return "complete", ""
	}
}

func mailProviderLines(mail mailstream.MailSnapshot) (int, []MailProviderTestLine) {
	lines := make([]MailProviderTestLine, 0, len(mail.Lines))
	for i, line := range mail.Lines {
		lines = append(lines, MailProviderTestLine{
			Slot: i + 1, Allocated: line.Allocated, Ready: line.Ready, IMAPLatencyMS: line.IMAPLatencyMillis,
			IMAPLatencyFresh: line.IMAPLatencyFresh, AppendCompletionMS: line.AppendCompletionMS,
			DataAppends: line.DataAppended, ControlAppends: line.ControlAppended, DataMIMEBytes: line.DataMIMEBytes,
			ControlMIMEBytes: line.ControlMIMEBytes, WriterReconnects: line.WriterReconnects,
			ControlReconnects: line.ControlReconnects, EmptyControlFetches: line.EmptyControlFetches,
			ControlBackpressure: line.ControlBackpressure, StoragePressure: line.StoragePressure,
		})
	}
	return mail.AllocatedAccounts, lines
}

type mailProviderTrial struct {
	open, echo, transaction time.Duration
	failure                 string
}

func runMailProviderCell(ctx context.Context, cell mailProviderCell, open func(context.Context) (net.Conn, error)) MailProviderTestCase {
	started := time.Now()
	result := MailProviderTestCase{
		PayloadBytes: cell.size, SpacingMS: cell.spacing.Milliseconds(), Parallelism: cell.parallel,
		Connection: "fresh", Planned: cell.parallel * mailProviderRounds, FailureCounts: make(map[string]int),
	}
	if cell.reuse {
		result.Connection = "reuse"
	}
	work, stop := context.WithCancel(ctx)
	defer stop()
	workers := make(chan []mailProviderTrial, cell.parallel)
	for range cell.parallel {
		go func() { workers <- exerciseMailProviderWorker(work, stop, cell, open) }()
	}
	var opens, echoes, transactions []time.Duration
	for range cell.parallel {
		for _, trial := range <-workers {
			result.Attempts++
			if trial.open > 0 {
				opens = append(opens, trial.open)
			}
			if trial.failure != "" {
				result.Errors++
				result.FailureCounts[trial.failure]++
				continue
			}
			result.Verified++
			echoes = append(echoes, trial.echo)
			transactions = append(transactions, trial.transaction)
		}
	}
	elapsed := time.Since(started)
	result.ElapsedMS = elapsed.Milliseconds()
	result.OpenSamples = len(opens)
	result.OpenMinMS, result.OpenP50MS, result.OpenP95MS, result.OpenMaxMS = mailProviderPercentiles(opens)
	result.EchoMinMS, result.EchoP50MS, result.EchoP95MS, result.EchoMaxMS = mailProviderPercentiles(echoes)
	result.TransactionMinMS, result.TransactionP50MS, result.TransactionP95MS, result.TransactionMaxMS = mailProviderPercentiles(transactions)
	result.GoodputBPS = int64(float64(8*result.Verified*cell.size) / elapsed.Seconds())
	return result
}

func exerciseMailProviderWorker(ctx context.Context, stop context.CancelFunc, cell mailProviderCell, open func(context.Context) (net.Conn, error)) []mailProviderTrial {
	var conn net.Conn
	closeConn := func() {
		if conn != nil {
			_ = conn.Close()
			conn = nil
		}
	}
	defer closeConn()
	var trials []mailProviderTrial
	for i := 0; i < mailProviderRounds && ctx.Err() == nil; i++ {
		start := time.Now()
		attempt, cancel := context.WithTimeout(ctx, mailProviderAttemptTime)
		var result mailProviderTrial
		var err error
		if conn == nil {
			conn, err = open(attempt)
			if err == nil {
				result.open = time.Since(start)
			}
		}
		if err == nil {
			echoStart := time.Now()
			err = verifyMailProviderEcho(attempt, conn, cell.size)
			result.echo = time.Since(echoStart)
		}
		result.transaction = time.Since(start)
		result.failure = mailProviderFailure(err)
		cancel()
		trials = append(trials, result)
		if errors.Is(err, errMailProviderMismatch) {
			stop()
			break
		}
		if !cell.reuse {
			closeConn()
		} else if err != nil {
			// A poisoned stream cannot represent the same reuse case after retry.
			break
		}
		if i+1 < mailProviderRounds && cell.spacing > 0 {
			timer := time.NewTimer(cell.spacing)
			select {
			case <-timer.C:
			case <-ctx.Done():
			}
			timer.Stop()
		}
	}
	return trials
}

func verifyMailProviderEcho(ctx context.Context, conn net.Conn, size int) error {
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()
	body := make([]byte, size)
	if _, err := rand.Read(body); err != nil {
		return err
	}
	written := make(chan error, 1)
	go func() {
		_, err := io.Copy(conn, bytes.NewReader(body))
		written <- err
	}()
	reply := make([]byte, size)
	_, readErr := io.ReadFull(conn, reply)
	if readErr != nil {
		_ = conn.SetDeadline(time.Now())
	}
	writeErr := <-written
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := errors.Join(readErr, writeErr); err != nil {
		return err
	}
	if !bytes.Equal(body, reply) {
		return errMailProviderMismatch
	}
	return nil
}

func mailProviderFailure(err error) string {
	var networkError net.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errMailProviderMismatch):
		return "integrity"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &networkError) && networkError.Timeout():
		return "timeout"
	case errors.Is(err, io.EOF), errors.Is(err, mailstream.ErrClosed):
		return "closed"
	default:
		return "transfer"
	}
}

func mailProviderPercentiles(samples []time.Duration) (minMS, p50, p95, maxMS float64) {
	if len(samples) == 0 {
		return 0, 0, 0, 0
	}
	slices.Sort(samples)
	n := len(samples)
	p50 = float64(samples[(n-1)/2]+samples[n/2]) / float64(2*time.Millisecond)
	p95 = float64(samples[(95*n-1)/100]) / float64(time.Millisecond)
	return float64(samples[0]) / float64(time.Millisecond), p50, p95, float64(samples[n-1]) / float64(time.Millisecond)
}

func verifiedMailProviderCase(result MailProviderTestCase) bool {
	if result.FailureCounts == nil || (result.Parallelism != 1 && result.Parallelism != 2 && result.Parallelism != 4) {
		return false
	}
	if result.Planned != mailProviderRounds*result.Parallelism || result.Attempts != result.Planned || result.Verified != result.Planned || result.Errors != 0 || result.GoodputBPS <= 0 {
		return false
	}
	if latency := result.TransactionP95MS; latency <= 0 || math.IsNaN(latency) || math.IsInf(latency, 0) {
		return false
	}
	for _, n := range result.FailureCounts {
		if n != 0 {
			return false
		}
	}
	return true
}

// Recommendations compare settings only within one payload size. A transport
// or integrity failure vetoes them, while a bounded stop can preserve earlier
// complete size comparisons.
func mailProviderRecommendations(report MailProviderTestReport) ([]MailProviderRecommendation, bool) {
	result := []MailProviderRecommendation{}
	completed := report.State == "complete" && report.Error == ""
	boundedStop := report.State == "failed" && (report.Error == "time_limit" || report.Error == "byte_limit")
	if (!completed && !boundedStop) || (completed && report.SkippedCases != 0) {
		return result, false
	}
	grid := mailProviderGrid()
	if report.TotalCases != len(grid) || report.CompletedCases != len(report.Cases) || report.SkippedCases < 0 || report.CompletedCases+report.SkippedCases != len(grid) {
		return result, false
	}
	allowed := make(map[mailProviderCell]bool, len(grid))
	required := make(map[int]int)
	var sizeOrder []int
	for _, cell := range grid {
		allowed[cell] = true
		if required[cell.size] == 0 {
			sizeOrder = append(sizeOrder, cell.size)
		}
		required[cell.size]++
	}
	bySize := make(map[int][]int)
	verified, bytes := 0, 0
	for i, candidate := range report.Cases {
		if candidate.FailureCounts["integrity"] != 0 || candidate.FailureCounts["cancelled"] != 0 || required[candidate.PayloadBytes] == 0 || candidate.Verified < 0 || candidate.Verified > 4*mailProviderRounds {
			return result, false
		}
		if verifiedMailProviderCase(candidate) {
			verified++
		}
		bytes += candidate.PayloadBytes * candidate.Verified
		bySize[candidate.PayloadBytes] = append(bySize[candidate.PayloadBytes], i)
	}
	if report.VerifiedCases != verified || report.FailedCases != report.CompletedCases-verified || report.VerifiedBytesPerDirection != bytes {
		return result, false
	}
	for _, size := range sizeOrder {
		indices := bySize[size]
		if len(indices) != required[size] {
			continue
		}
		best := MailProviderRecommendation{size, indices[0], indices[0]}
		seen := make(map[mailProviderCell]bool, len(indices))
		for _, i := range indices {
			candidate := report.Cases[i]
			if !verifiedMailProviderCase(candidate) || (candidate.Connection != "fresh" && candidate.Connection != "reuse") || (candidate.SpacingMS != 0 && candidate.SpacingMS != 100) {
				break
			}
			cell := mailProviderCell{size, candidate.Parallelism, time.Duration(candidate.SpacingMS) * time.Millisecond, candidate.Connection == "reuse"}
			if !allowed[cell] || seen[cell] {
				break
			}
			seen[cell] = true
			if candidate.TransactionP95MS < report.Cases[best.LatencyCaseIndex].TransactionP95MS {
				best.LatencyCaseIndex = i
			}
			if candidate.GoodputBPS > report.Cases[best.GoodputCaseIndex].GoodputBPS {
				best.GoodputCaseIndex = i
			}
		}
		if len(seen) == required[size] {
			result = append(result, best)
		}
	}
	full := completed && verified == len(grid) && len(result) == len(required)
	return result, full
}
