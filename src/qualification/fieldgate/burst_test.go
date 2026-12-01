package fieldgate

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRC4BurstGateRejectsActualRC3(t *testing.T) {
	b, e := os.ReadFile("testdata/rc3-burst-negative.json")
	if e != nil {
		t.Fatal(e)
	}
	var r BurstResult
	if e = json.Unmarshal(b, &r); e != nil {
		t.Fatal(e)
	}
	report := AssessBursts(r, 3)
	p := strings.Join(report.Problems, "\n")
	if report.VerifiedStreams != 111 || report.BurstHeartbeat.Max != 342 || !strings.Contains(p, "heartbeat spike") || !strings.Contains(p, "application spike") || !strings.Contains(p, "burst jitter") {
		t.Fatalf("did not detect recorded RC3 burst: %+v", report)
	}
	if strings.Contains(p, "native open integrity") || strings.Contains(p, "incomplete field burst") {
		t.Fatalf("rejected for wrong reason: %s", p)
	}
}
func TestRC4BurstGateChecksIntegrityAndEverySpike(t *testing.T) {
	b, e := os.ReadFile("testdata/rc3-burst-negative.json")
	if e != nil {
		t.Fatal(e)
	}
	var r BurstResult
	if e = json.Unmarshal(b, &r); e != nil {
		t.Fatal(e)
	}
	// Synthetic gate unit fixture only, not measured candidate performance.
	for i := range r.Phases {
		p := &r.Phases[i]
		for i := range p.Application {
			p.Application[i] = 100
		}
		for i := range p.Heartbeat {
			p.Heartbeat[i] = 80
		}
		for i := range p.OpenMillis {
			p.OpenMillis[i] = 500
		}
	}
	if p := AssessBursts(r, 3).Problems; len(p) != 0 {
		t.Fatal(p)
	}
	r.Phases[1].Application[0] = 201
	if p := strings.Join(AssessBursts(r, 3).Problems, "\n"); !strings.Contains(p, "application spike") {
		t.Fatal(p)
	}
	r.Phases[1].Verified--
	r.Diagnostics.Native.OpenFailures = 1
	if p := strings.Join(AssessBursts(r, 3).Problems, "\n"); !strings.Contains(p, "incorrect verified streams") || !strings.Contains(p, "native open integrity") {
		t.Fatal(p)
	}
}
