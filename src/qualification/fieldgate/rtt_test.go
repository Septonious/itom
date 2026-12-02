package fieldgate

import "testing"

func TestHomeProbeScheduleDetectsOmittedSlotsAndSubstitutions(t *testing.T) {
	grant := []string{"a", "b"}
	schedule := AccountProbeSchedule{StartUS: 1250, EndUS: 502_000, IntervalUS: HomeProbeInterval.Microseconds()}
	rows := []AccountSample{
		{SinceMS: 1, Account: "a", RTT: 100, TransportRTT: 99, IssueDelayUS: 1000},
		{SinceMS: 251, Account: "b", Error: "deadline"},
		{SinceMS: 501, Account: "a", RTT: 100, TransportRTT: 100},
	}
	if err := schedule.check(grant, rows); err != nil {
		t.Fatal(err)
	}
	if err := schedule.check(grant, rows[:2]); err == nil {
		t.Fatal("omitted last slot accepted")
	}
	for _, invalid := range []AccountSample{
		{SinceMS: 500, Account: "a", RTT: 100, TransportRTT: 100},
		{SinceMS: 501, Account: "b", RTT: 100, TransportRTT: 100},
		{SinceMS: 501, Account: "a", RTT: 100, TransportRTT: 100, IssueDelayUS: 1000},
	} {
		rows[2] = invalid
		if err := schedule.check(grant, rows); err == nil {
			t.Fatalf("invalid slot accepted: %+v", invalid)
		}
	}
}

func TestRTTReportPreservesFailuresAndDistributions(t *testing.T) {
	var probes []ApplicationProbe
	for i := 20; i > 0; i-- {
		probes = append(probes, ApplicationProbe{Phase: "duplex", ElapsedUS: int64(i) * 1000})
	}
	probes = append(probes, ApplicationProbe{Phase: "duplex", ElapsedUS: 3_000_000, Error: "timeout"})
	report := SummarizeRTT(probes, []AccountSample{
		{Phase: "duplex", Account: "a01", RTT: 100},
		{Phase: "duplex", Account: "a02", RTT: 200},
		{Phase: "duplex", Account: "a03", Error: "timeout"},
		{Phase: "duplex", Account: "a04", RTT: -1},
	}, []float64{90, 100}, 2)
	app := report.Application["duplex"]
	if d := app.Distribution; d == nil || d.Count != 20 || d.Min != 1 || d.Median != 10.5 || d.P95 != 19 || d.Max != 20 || app.Failures != 1 {
		t.Fatalf("incorrect application distribution: %+v %+v", app, d)
	}
	account := report.AccountPhase["duplex"]
	if d := account.Distribution; d == nil || d.Count != 2 || d.Median != 150 || d.P95 != 200 || account.Failures != 1 || account.Invalid != 1 {
		t.Fatalf("incorrect account phase: %+v %+v", account, d)
	}
	if a := report.Accounts["duplex"]["a03"]; a.Distribution != nil || a.Failures != 1 {
		t.Fatalf("missing timeout-only account: %+v", a)
	}
	if report.Quiet == nil || report.Quiet.Failures != 2 || report.Quiet.Distribution.Min != 90 {
		t.Fatalf("missing transport-only evidence: %+v", report.Quiet)
	}
}
