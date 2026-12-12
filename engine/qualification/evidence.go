package qualification

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ProbeSpec is a scheduled application observation. IDs must be unique within
// a trial. The measurement harness declares the schedule before either run.
type ProbeSpec struct {
	ID           string
	At, Deadline time.Duration
}

// ProbeResult uses offsets on one monotonic measurement clock, not wall time.
// A timeout is recorded explicitly; it must not be dropped or treated as zero.
type ProbeResult struct {
	ID              string
	Sent, Completed time.Duration
	TimedOut        bool
}

// Interval is one fixed receiver-verified goodput interval. Bytes are unique
// verified sink bytes, not source writes, retransmissions, or wire bytes.
type Interval struct {
	Start    time.Duration
	Up, Down uint64
}
type Evidence struct {
	SourceSHA, FixtureSHA string
	Seed                  int64
	Duration, Step        time.Duration
	Expected              []ProbeSpec
	Probes                []ProbeResult
	Intervals             []Interval
	IntegrityErrors       int
}
type EvidenceReport struct {
	ExpectedTimeouts           int
	RTT                        Distribution
	WorstUpMbps, WorstDownMbps float64
	UpMbps, DownMbps           float64
}

const (
	maxEvidenceDuration = 24 * time.Hour
	maxEvidenceRecords  = 100000
)

func validSHA(s string, n int) bool {
	if len(s) != 2*n || strings.Trim(s, "0") == "" {
		return false
	}
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == n
}

// Labels must survive encoding without replacement and must not introduce
// control characters into offline diagnostics or ambiguous whitespace.
func validEvidenceLabel(s string) bool {
	if len(s) == 0 || len(s) > 128 || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// InspectEvidence checks completeness of a trace before computing a report.
// Every scheduled probe and every interval must exist exactly once. It rejects
// timeouts, schedule mismatches, unverified identities, and duplicate records.
func InspectEvidence(e Evidence, sliding time.Duration) (EvidenceReport, error) {
	return inspectEvidence(e, sliding, nil)
}

// An explicit recovery fixture may allow a timeout at a declared deadline.
// Healthy callers always pass nil and reject every timeout.
func inspectEvidence(e Evidence, sliding time.Duration, allowTimeout func(ProbeSpec) bool) (EvidenceReport, error) {
	var report EvidenceReport
	if !validSHA(e.SourceSHA, 20) || !validSHA(e.FixtureSHA, 32) || e.IntegrityErrors != 0 {
		return report, errors.New("invalid identity or integrity")
	}
	if e.Duration <= 0 || e.Duration > maxEvidenceDuration || e.Step <= 0 || e.Duration%e.Step != 0 || e.Duration/e.Step > maxEvidenceRecords || sliding <= 0 || sliding%e.Step != 0 || sliding > e.Duration {
		return report, errors.New("invalid measurement grid")
	}
	if len(e.Expected) == 0 || len(e.Expected) > maxEvidenceRecords || len(e.Expected) != len(e.Probes) || int64(len(e.Intervals)) != int64(e.Duration/e.Step) {
		return report, errors.New("incomplete trace")
	}
	scheduled := make(map[string]ProbeSpec, len(e.Expected))
	for _, p := range e.Expected {
		if !validEvidenceLabel(p.ID) || p.At < 0 || p.Deadline <= p.At || p.Deadline > e.Duration {
			return report, errors.New("invalid scheduled probe")
		}
		if _, ok := scheduled[p.ID]; ok {
			return report, errors.New("duplicate scheduled probe")
		}
		scheduled[p.ID] = p
	}
	rtts := make([]time.Duration, 0, len(e.Probes))
	for _, p := range e.Probes {
		spec, ok := scheduled[p.ID]
		if !ok {
			return report, errors.New("unknown or duplicate probe result")
		}
		delete(scheduled, p.ID)
		if p.TimedOut {
			if allowTimeout == nil || !allowTimeout(spec) || p.Sent < spec.At || p.Sent >= spec.Deadline || p.Completed != spec.Deadline {
				return report, fmt.Errorf("failed probe %s", p.ID)
			}
			report.ExpectedTimeouts++
			continue
		}
		if p.Sent < spec.At || p.Completed <= p.Sent || p.Completed > spec.Deadline {
			return report, fmt.Errorf("failed probe %s", p.ID)
		}
		// Include local dispatch delay rather than rewarding a late dispatch.
		rtts = append(rtts, p.Completed-spec.At)
	}
	d, err := RTT(rtts)
	if err != nil {
		return report, err
	}
	report.RTT = d
	var totalUp, totalDown, windowUp, windowDown uint64
	sum := func(a, b uint64) (uint64, error) {
		if math.MaxUint64-a < b {
			return 0, errors.New("counter overflow")
		}
		return a + b, nil
	}
	k := int(sliding / e.Step)
	report.WorstUpMbps, report.WorstDownMbps = math.Inf(1), math.Inf(1)
	rate := func(n uint64, d time.Duration) float64 { return float64(n) * 8 / d.Seconds() / 1e6 }
	for i, v := range e.Intervals {
		if v.Start != time.Duration(i)*e.Step {
			return report, errors.New("missing or out-of-order interval")
		}
		totalUp, err = sum(totalUp, v.Up)
		if err != nil {
			return report, err
		}
		totalDown, err = sum(totalDown, v.Down)
		if err != nil {
			return report, err
		}
		if i >= k {
			windowUp -= e.Intervals[i-k].Up
			windowDown -= e.Intervals[i-k].Down
		}
		windowUp, err = sum(windowUp, v.Up)
		if err != nil {
			return report, err
		}
		windowDown, err = sum(windowDown, v.Down)
		if err != nil {
			return report, err
		}
		if i+1 >= k {
			report.WorstUpMbps = math.Min(report.WorstUpMbps, rate(windowUp, sliding))
			report.WorstDownMbps = math.Min(report.WorstDownMbps, rate(windowDown, sliding))
		}
	}
	report.UpMbps = rate(totalUp, e.Duration)
	report.DownMbps = rate(totalDown, e.Duration)
	return report, nil
}

// CompareEvidence compares identical schedules on distinct immutable source
// identities. Thresholds are explicit caller policy: no historical number or
// improvement target is inferred. A slow but complete baseline is valid.
type ComparisonPolicy struct{ MaxRegression, MinImprovement float64 }

func CompareEvidence(old, new Evidence, sliding time.Duration, policy ComparisonPolicy) (EvidenceReport, EvidenceReport, error) {
	var a, b EvidenceReport
	if strings.EqualFold(old.SourceSHA, new.SourceSHA) || old.FixtureSHA != new.FixtureSHA || old.Seed != new.Seed || old.Duration != new.Duration || old.Step != new.Step || len(old.Expected) != len(new.Expected) {
		return a, b, errors.New("unmatched evidence")
	}
	for i := range old.Expected {
		if old.Expected[i] != new.Expected[i] {
			return a, b, errors.New("unmatched probe schedules")
		}
	}
	if math.IsNaN(policy.MaxRegression) || math.IsNaN(policy.MinImprovement) || policy.MaxRegression < 0 || policy.MaxRegression >= 1 || policy.MinImprovement <= 0 || policy.MinImprovement >= 1 {
		return a, b, errors.New("invalid comparison policy")
	}
	var err error
	a, err = InspectEvidence(old, sliding)
	if err != nil {
		return a, b, err
	}
	b, err = InspectEvidence(new, sliding)
	if err != nil {
		return a, b, err
	}
	oldRates := []float64{a.UpMbps, a.DownMbps, a.WorstUpMbps, a.WorstDownMbps}
	newRates := []float64{b.UpMbps, b.DownMbps, b.WorstUpMbps, b.WorstDownMbps}
	oldRTT := []time.Duration{a.RTT.Median, a.RTT.P95, a.RTT.Max}
	newRTT := []time.Duration{b.RTT.Median, b.RTT.P95, b.RTT.Max}
	improved := false
	for i, v := range oldRates {
		if v <= 0 {
			return a, b, errors.New("zero-rate baseline requires separate recovery verdict")
		}
		if newRates[i] < v*(1-policy.MaxRegression) {
			return a, b, errors.New("goodput regression")
		}
		if newRates[i] >= v*(1+policy.MinImprovement) {
			improved = true
		}
	}
	for i, v := range oldRTT {
		if float64(newRTT[i]) > float64(v)*(1+policy.MaxRegression) {
			return a, b, errors.New("RTT regression")
		}
		if float64(newRTT[i]) <= float64(v)*(1-policy.MinImprovement) {
			improved = true
		}
	}
	if !improved {
		return a, b, errors.New("no meaningful improvement")
	}
	return a, b, nil
}
