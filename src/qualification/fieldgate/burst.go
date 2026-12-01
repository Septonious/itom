package fieldgate

import (
	"fmt"
	"math"
)

// BurstPhase is independent from the sustained speed qualification. A phase
// with zero streams is the idle reference, not a missing workload.
type BurstPhase struct {
	Name          string    `json:"name"`
	Streams       int       `json:"streams"`
	Verified      int       `json:"verified_streams"`
	VerifiedBytes int       `json:"verified_echo_bytes"`
	Application   []float64 `json:"application_ms"`
	Heartbeat     []float64 `json:"heartbeat_ms"`
	OpenMillis    []float64 `json:"open_tls_ms"`
}
type BurstResult struct {
	Success     bool                             `json:"success"`
	Stage       string                           `json:"stage"`
	Phases      []BurstPhase                     `json:"field_bursts"`
	Diagnostics struct{ Native *NativeCounters } `json:"diagnostics"`
}
type BurstReport struct {
	IdleApp, BurstApp, IdleHeartbeat, BurstHeartbeat                   Distribution
	IdleJitter, BurstJitter, IdleHeartbeatJitter, BurstHeartbeatJitter float64
	OpenTLS                                                            Distribution
	VerifiedStreams                                                    int
	Problems                                                           []string
}

// AssessBursts rejects an observed spike even if average or pooled P95 looks
// good. The idle reference is measured in the same session. Consecutive
// differences do not cross phase boundaries. The allowed P95 rise (25 ms) and
// jitter ceiling (25 ms) are explicit engineering thresholds; do not confuse
// them with Speedtest's implementation-specific jitter statistic.
func AssessBursts(r BurstResult, repeats int) BurstReport {
	var out BurstReport
	fail := func(f string, args ...any) { out.Problems = append(out.Problems, fmt.Sprintf(f, args...)) }
	if repeats < 3 || len(r.Phases) != 3*repeats || !r.Success || r.Stage != "field_bursts_complete" {
		fail("incomplete field burst workload")
	}
	var idleA, burstA, idleH, burstH, opens []float64
	var ji, jb, jhi, jhb float64
	var ni, nb, nhi, nhb int
	add := func(v []float64, sum *float64, count *int) {
		for i := 1; i < len(v); i++ {
			*sum += math.Abs(v[i] - v[i-1])
			(*count)++
		}
	}
	for i, p := range r.Phases {
		n := []int{0, 16, 21}[i%3]
		if p.Name != fmt.Sprintf("trial_%d_open_%d", i/3+1, n) || p.Streams != n || p.Verified != n || p.VerifiedBytes != 1536*n || len(p.OpenMillis) != n {
			fail("phase %d: missing or incorrect verified streams", i)
		}
		for name, v := range map[string][]float64{"application": p.Application, "heartbeat": p.Heartbeat} {
			d, e := Summarize(v)
			minCount := 2
			if name == "application" {
				minCount = 10
			}
			if e != nil || d.Count < minCount {
				fail("%s: insufficient %s evidence", p.Name, name)
			} else if d.Max > 200 {
				fail("%s: %s spike %.1f ms exceeds 200 ms", p.Name, name, d.Max)
			}
		}
		if n == 0 {
			idleA = append(idleA, p.Application...)
			idleH = append(idleH, p.Heartbeat...)
			add(p.Application, &ji, &ni)
			add(p.Heartbeat, &jhi, &nhi)
		} else {
			burstA = append(burstA, p.Application...)
			burstH = append(burstH, p.Heartbeat...)
			add(p.Application, &jb, &nb)
			add(p.Heartbeat, &jhb, &nhb)
		}
		opens = append(opens, p.OpenMillis...)
		out.VerifiedStreams += p.Verified
	}
	for _, x := range []struct {
		v []float64
		d *Distribution
	}{{idleA, &out.IdleApp}, {burstA, &out.BurstApp}, {idleH, &out.IdleHeartbeat}, {burstH, &out.BurstHeartbeat}, {opens, &out.OpenTLS}} {
		var e error
		*x.d, e = Summarize(x.v)
		if e != nil {
			fail("missing RTT/open distribution: %v", e)
		}
	}
	if ni > 0 {
		out.IdleJitter = ji / float64(ni)
	}
	if nb > 0 {
		out.BurstJitter = jb / float64(nb)
	}
	if nhi > 0 {
		out.IdleHeartbeatJitter = jhi / float64(nhi)
	}
	if nhb > 0 {
		out.BurstHeartbeatJitter = jhb / float64(nhb)
	}
	if ni == 0 || nb == 0 || nhi == 0 || nhb == 0 {
		fail("missing consecutive jitter samples")
	}
	if out.BurstApp.P95 > out.IdleApp.P95+25 {
		fail("application burst P95 rises %.1f ms", out.BurstApp.P95-out.IdleApp.P95)
	}
	if out.BurstHeartbeat.P95 > out.IdleHeartbeat.P95+25 {
		fail("heartbeat burst P95 rises %.1f ms", out.BurstHeartbeat.P95-out.IdleHeartbeat.P95)
	}
	if out.BurstJitter > 25 || out.BurstHeartbeatJitter > 25 {
		fail("burst jitter exceeds 25 ms: app %.1f, heartbeat %.1f", out.BurstJitter, out.BurstHeartbeatJitter)
	}
	if out.OpenTLS.Max > 3000 {
		fail("TLS setup stalled for %.1f ms", out.OpenTLS.Max)
	}
	n := r.Diagnostics.Native
	if n == nil || n.OpenAttempts != 37*repeats+1 || n.OpenEstablished != n.OpenAttempts || n.OpenFailures != 0 || n.OpenTimeouts != 0 || n.WorkerRefusals != 0 || n.DNSFailures != 0 {
		fail("native open integrity failed")
	}
	return out
}
