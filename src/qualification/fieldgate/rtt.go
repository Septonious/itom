package fieldgate

import "math"

// ApplicationProbe records wall-clock correlation and monotonic elapsed time.
type ApplicationProbe struct {
	Phase       string `json:"phase"`
	StartUnixUS int64  `json:"start_unix_us"`
	StartUS     int64  `json:"since_start_us"`
	ElapsedUS   int64  `json:"elapsed_us"`
	Error       string `json:"error,omitempty"`
}

type RTTSeries struct {
	Distribution *Distribution `json:"distribution"`
	Failures     int           `json:"failed"`
	Invalid      int           `json:"invalid"`
}

type RTTReport struct {
	Application  map[string]RTTSeries            `json:"application"`
	AccountPhase map[string]RTTSeries            `json:"same_account_by_phase"`
	Accounts     map[string]map[string]RTTSeries `json:"same_account_by_phase_and_id"`
	Quiet        *RTTSeries                      `json:"transport_idle,omitempty"`
}

type rttSamples struct {
	values          []float64
	failed, invalid int
}

func (s *rttSamples) add(value float64, failed bool) {
	switch {
	case failed:
		s.failed++
	case value <= 0 || math.IsInf(value, 0) || math.IsNaN(value):
		s.invalid++
	default:
		s.values = append(s.values, value)
	}
}

func (s *rttSamples) report() RTTSeries {
	report := RTTSeries{Failures: s.failed, Invalid: s.invalid}
	if d, err := Summarize(s.values); err == nil {
		report.Distribution = &d
	}
	return report
}

func sampleFor(groups map[string]*rttSamples, key string) *rttSamples {
	if groups[key] == nil {
		groups[key] = &rttSamples{}
	}
	return groups[key]
}

func reportGroups(groups map[string]*rttSamples) map[string]RTTSeries {
	report := make(map[string]RTTSeries, len(groups))
	for key, samples := range groups {
		report[key] = samples.report()
	}
	return report
}

// SummarizeRTT reports successful samples separately from unsuccessful attempts.
func SummarizeRTT(app []ApplicationProbe, accounts []AccountSample, quiet []float64, quietFailures int) RTTReport {
	application := make(map[string]*rttSamples)
	for _, probe := range app {
		sampleFor(application, probe.Phase).add(float64(probe.ElapsedUS)/1000, probe.Error != "")
	}
	accountPhases := make(map[string]*rttSamples)
	byAccount := make(map[string]map[string]*rttSamples)
	for _, probe := range accounts {
		sampleFor(accountPhases, probe.Phase).add(probe.RTT, probe.Error != "")
		if byAccount[probe.Phase] == nil {
			byAccount[probe.Phase] = make(map[string]*rttSamples)
		}
		sampleFor(byAccount[probe.Phase], probe.Account).add(probe.RTT, probe.Error != "")
	}
	report := RTTReport{Application: reportGroups(application), AccountPhase: reportGroups(accountPhases),
		Accounts: make(map[string]map[string]RTTSeries, len(byAccount))}
	for phase, accounts := range byAccount {
		report.Accounts[phase] = reportGroups(accounts)
	}
	if len(quiet) != 0 || quietFailures != 0 {
		samples := rttSamples{failed: quietFailures}
		for _, rtt := range quiet {
			samples.add(rtt, false)
		}
		d := samples.report()
		report.Quiet = &d
	}
	return report
}
