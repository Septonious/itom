package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"itom.local/core/servercfg"
	"itom.local/mailstream"
)

func TestMailProviderGridCoversEverySupportedCombination(t *testing.T) {
	cells := mailProviderGrid()
	seen := make(map[mailProviderCell]bool)
	bytes := 16 << 10
	for _, cell := range cells {
		if seen[cell] {
			t.Fatalf("duplicate cell %+v", cell)
		}
		seen[cell] = true
		bytes += cell.size * cell.parallel * mailProviderRounds
	}
	if len(cells) != 72 || bytes > mailProviderBytes || !slices.Equal(cells, mailProviderGrid()) {
		t.Fatalf("matrix cases=%d bytes=%d", len(cells), bytes)
	}
	for i := 0; i < len(cells); i += 6 {
		seenSizes := make(map[int]bool)
		for _, cell := range cells[i : i+6] {
			seenSizes[cell.size] = true
		}
		if len(seenSizes) != 6 {
			t.Fatal("an early stop may omit a payload size", i)
		}
	}
}

func TestMailProviderEchoVerifiesLargeFreshAndReusedStreams(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, reuse := range []bool{false, true} {
		var opened atomic.Int32
		result := runMailProviderCell(ctx, mailProviderCell{size: 256 << 10, parallel: 4, reuse: reuse}, func(context.Context) (net.Conn, error) {
			opened.Add(1)
			p, q := net.Pipe()
			go func() {
				defer q.Close()
				_, _ = io.Copy(q, q)
			}()
			return p, nil
		})
		expectedOpens := int32(12)
		if reuse {
			expectedOpens = 4
		}
		if result.Attempts != 12 || result.Verified != 12 || opened.Load() != expectedOpens || result.OpenSamples != int(expectedOpens) || result.GoodputBPS == 0 {
			t.Fatalf("unexpected result %+v opens=%d", result, opened.Load())
		}
	}
}

func TestMailProviderEchoRejectsCorruption(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := runMailProviderCell(ctx, mailProviderCell{size: 64, parallel: 1, reuse: true}, func(context.Context) (net.Conn, error) {
		p, q := net.Pipe()
		go func() {
			defer q.Close()
			body := make([]byte, 64)
			if _, err := io.ReadFull(q, body); err == nil {
				body[0] ^= 1
				_, _ = q.Write(body)
			}
		}()
		return p, nil
	})
	if result.Attempts != 1 || result.Verified != 0 || result.FailureCounts["integrity"] != 1 {
		t.Fatalf("integrity failure was lost: %+v", result)
	}
}

func TestMailProviderEchoCancellationJoinsBlockedReadWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{})
	result := make(chan MailProviderTestCase, 1)
	p, q := net.Pipe()
	defer q.Close()
	go func() {
		result <- runMailProviderCell(ctx, mailProviderCell{size: 64 << 10, parallel: 1}, func(context.Context) (net.Conn, error) {
			close(entered)
			return p, nil
		})
	}()
	<-entered
	cancel()
	select {
	case got := <-result:
		if got.Verified != 0 || got.FailureCounts["cancelled"] != 1 {
			t.Fatalf("unexpected cancellation: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled echo leaked a read or a write")
	}
}

func TestMailProviderReportUsesNumericLineSlots(t *testing.T) {
	_, lines := mailProviderLines(mailstream.MailSnapshot{Lines: []mailstream.MailAccountSnapshot{{Account: "excluded-private-id", Ready: true, DataAppended: 2}}})
	encoded, err := json.Marshal(lines)
	if err != nil || len(lines) != 1 || lines[0].Slot != 1 || lines[0].DataAppends != 2 || strings.Contains(string(encoded), "excluded-private-id") {
		t.Fatalf("unsafe line details: %s (%v)", encoded, err)
	}
}

func TestMailProviderInvalidProfileAccountsForAllSkippedCases(t *testing.T) {
	var final MailProviderTestReport
	RunMailProviderTest(context.Background(), servercfg.Profile{}, t.TempDir(), nil, func(r MailProviderTestReport) { final = r })
	if final.State != "failed" || final.Error != "invalid_profile" || final.SkippedCases != final.TotalCases || len(final.Recommendations) != 0 {
		t.Fatalf("early failure was not counted: %+v", final)
	}
}

func completeMailProviderTestCases() []MailProviderTestCase {
	var results []MailProviderTestCase
	for _, cell := range mailProviderGrid() {
		attempts := mailProviderRounds * cell.parallel
		connection := "fresh"
		if cell.reuse {
			connection = "reuse"
		}
		results = append(results, MailProviderTestCase{
			PayloadBytes: cell.size, SpacingMS: cell.spacing.Milliseconds(), Parallelism: cell.parallel,
			Connection: connection, Planned: attempts, Attempts: attempts, Verified: attempts,
			TransactionP95MS: 20, GoodputBPS: 100, FailureCounts: map[string]int{},
		})
	}
	return results
}

func mailProviderReportForCases(cases []MailProviderTestCase) MailProviderTestReport {
	report := NewMailProviderTestReport()
	report.State = "complete"
	report.SkippedCases = report.TotalCases - len(cases)
	if report.SkippedCases > 0 {
		report.State, report.Error = "failed", "time_limit"
	}
	report.Cases = cases
	report.CompletedCases = len(cases)
	for _, candidate := range cases {
		report.VerifiedBytesPerDirection += candidate.PayloadBytes * candidate.Verified
		if verifiedMailProviderCase(candidate) {
			report.VerifiedCases++
		} else {
			report.FailedCases++
		}
	}
	return report
}

func TestMailProviderRecommendationsAllowOnlyVerifiedSizeOnBoundedStop(t *testing.T) {
	const size = 64
	var cases []MailProviderTestCase
	for _, candidate := range completeMailProviderTestCases() {
		if candidate.PayloadBytes == size {
			cases = append(cases, candidate)
		}
	}
	cases[1].TransactionP95MS = 10
	cases[2].GoodputBPS = 200
	cases[3].GoodputBPS = 200
	for _, code := range []string{"time_limit", "byte_limit"} {
		report := mailProviderReportForCases(cases)
		report.Error = code
		got, full := mailProviderRecommendations(report)
		if full || !slices.Equal(got, []MailProviderRecommendation{{size, 1, 2}}) {
			t.Fatalf("verified size comparisons were lost: %+v full=%t", got, full)
		}
	}
}

func TestMailProviderRecommendationsRejectInvalidSizeCoverage(t *testing.T) {
	var cases []MailProviderTestCase
	for _, candidate := range completeMailProviderTestCases() {
		if candidate.PayloadBytes == 64 {
			cases = append(cases, candidate)
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func([]MailProviderTestCase) []MailProviderTestCase
	}{
		{"duplicate", func(c []MailProviderTestCase) []MailProviderTestCase { c[0] = c[1]; return c }},
		{"not_enough_cells", func(c []MailProviderTestCase) []MailProviderTestCase { return c[1:] }},
		{"wrong_spacing", func(c []MailProviderTestCase) []MailProviderTestCase { c[0].SpacingMS = 50; return c }},
		{"wrong_connection", func(c []MailProviderTestCase) []MailProviderTestCase { c[0].Connection = "other"; return c }},
		{"wrong_attempts", func(c []MailProviderTestCase) []MailProviderTestCase { c[0].Attempts--; return c }},
		{"missing_failure_counts", func(c []MailProviderTestCase) []MailProviderTestCase { c[0].FailureCounts = nil; return c }},
		{"hidden_timeouts", func(c []MailProviderTestCase) []MailProviderTestCase {
			c[0].FailureCounts = map[string]int{"timeout": 1}
			return c
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, full := mailProviderRecommendations(mailProviderReportForCases(tc.mutate(slices.Clone(cases))))
			if len(got) != 0 || full {
				t.Fatalf("error was scored: %+v full=%t", got, full)
			}
		})
	}
}

func TestMailProviderRecommendationsRequiresTrustworthyReport(t *testing.T) {
	cases := completeMailProviderTestCases()
	report := mailProviderReportForCases(cases)
	got, full := mailProviderRecommendations(report)
	if !full || len(got) != 6 {
		t.Fatalf("full valid report was not scored: %+v full=%t", got, full)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*MailProviderTestReport)
	}{
		{"mistaken_reported_success", func(r *MailProviderTestReport) { r.VerifiedCases-- }},
		{"mistaken_byte_count", func(r *MailProviderTestReport) { r.VerifiedBytesPerDirection++ }},
		{"cancelled", func(r *MailProviderTestReport) { r.State, r.Error = "cancelled", "cancelled" }},
		{"cleanup_failure", func(r *MailProviderTestReport) { r.State, r.Error = "failed", "session_cleanup_failed" }},
		{"session_lost", func(r *MailProviderTestReport) { r.State, r.Error = "failed", "session_unavailable" }},
		{"integrity_failure", func(r *MailProviderTestReport) { r.State, r.Error = "failed", "integrity" }},
		{"hidden_integrity_failure", func(r *MailProviderTestReport) {
			r.Cases[0].FailureCounts = map[string]int{"integrity": 1}
			r.VerifiedCases--
			r.FailedCases++
		}},
		{"hidden_cancellation", func(r *MailProviderTestReport) {
			r.Cases[0].FailureCounts = map[string]int{"cancelled": 1}
			r.VerifiedCases--
			r.FailedCases++
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := report
			copy.Cases = slices.Clone(report.Cases)
			tc.mutate(&copy)
			if got, full := mailProviderRecommendations(copy); len(got) != 0 || full {
				t.Fatalf("invalid report was scored: %+v full=%t", got, full)
			}
		})
	}
	cases[0].Attempts--
	report = mailProviderReportForCases(cases)
	if got, full := mailProviderRecommendations(report); full || len(got) != 5 {
		t.Fatalf("a single incomplete size was not isolated: %+v full=%t", got, full)
	}
}

func TestMailProviderCleanupFailureVetoesBoundedStop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), -time.Second)
	defer cancel()
	for _, reason := range []string{"", "byte_limit", "time_limit", "session_unavailable", "integrity"} {
		state, got := mailProviderTerminal(ctx, mailProviderAfterClose(reason, errors.New("test ledger I/O error")))
		want := "session_cleanup_failed"
		if reason == "integrity" {
			want = "integrity"
		}
		if state != "failed" || got != want {
			t.Fatalf("definite %q outcome was lost: state=%q reason=%q", want, state, got)
		}
	}
	if state, reason := mailProviderTerminal(ctx, mailProviderAfterClose("byte_limit", nil)); state != "failed" || reason != "time_limit" {
		t.Fatalf("incorrect ordinary deadline state=%q reason=%q", state, reason)
	}
}
