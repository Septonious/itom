package measure

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

func field(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 3, 64)
}
func accountLabel(idx int) string {
	if idx < 0 {
		return "endpoint"
	}
	return fmt.Sprintf("A%d", idx+1)
}
func accountList(indices []int) string {
	ids := make([]string, len(indices))
	for i, idx := range indices {
		ids[i] = accountLabel(idx)
	}
	return strings.Join(ids, ",")
}

// Text renders every observation, including errors, for both the Android copy
// field and the CLI. JSON carries the same unrounded data for machine analysis.
func Text(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "IMAP infrastructure diagnostics • %s\n%s  |  %s  |  %s\n%s to %s UTC\n", r.Version, r.Endpoint, r.Mode, r.Result, r.StartedUTC, r.EndedUTC)
	for _, k := range slices.Sorted(maps.Keys(r.Configuration)) {
		fmt.Fprintf(&b, "%s=%v  ", k, r.Configuration[k])
	}
	fieldText(&b, r)
	b.WriteString("\n\nCAPABILITIES AND CHECKS\n")
	for _, caps := range []struct {
		label string
		data  map[int][]string
	}{{"before login", r.PreAuth}, {"after login", r.Capabilities}} {
		for _, a := range slices.Sorted(maps.Keys(caps.data)) {
			fmt.Fprintf(&b, "%s  %s  %s\n", accountLabel(a), caps.label, strings.Join(caps.data[a], " "))
		}
	}
	for _, v := range r.Checks {
		fmt.Fprintf(&b, "%s  %s  %s  %s\n", accountLabel(v.Account), v.Name, v.State, v.Detail)
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "Warning  %s\n", w)
	}
	b.WriteString("\nTRANSFER RATES • decimal Mbps, prepared payloads, measured operation wall time\nlayout  worker accounts  operation  messages/worker  input B  start ms  duration ms  payload TX/RX B  TX/RX Mbps  result\n")
	for _, g := range r.Groups {
		fmt.Fprintf(&b, "%s  %s  %s  %d  %d  %.3f  %.3f  %d/%d  %.3f/%.3f  %s\n", g.Layout, accountList(g.Accounts), g.Phase, g.Messages, g.Size, g.StartMS, g.WallMS, g.PayloadTX, g.PayloadRX, g.TXMbps, g.RXMbps, g.Result)
	}
	b.WriteString("\nIDLE / LOAD WINDOWS • offered background payload vs verified mailbox payload\ncondition  start ms  wall ms  verified B  verified Mbps  result\n")
	for _, w := range r.Load {
		rate := float64(0)
		if w.WallMS > 0 {
			rate = float64(w.VerifiedBytes) * 8 / w.WallMS / 1000
		}
		fmt.Fprintf(&b, "%s  %.3f  %.3f  %d  %.4f  %s\n", w.Condition, w.StartMS, w.WallMS, w.VerifiedBytes, rate, w.Result)
	}
	b.WriteString("\nPUBLICATION SAMPLES • ms from submitting each message on one monotonic clock\naccount  run ms  method  load  seq  payload B  polls  last empty query start  seen  APPEND tag  verified body  seen minus tag  append/observe/verify\n")
	for _, p := range r.Publications {
		label := p.Condition
		if label == "" {
			label = "baseline"
		}
		fmt.Fprintf(&b, "%s  %.3f  %s  %s  %d  %d  %d  %s  %s  %s  %s  %s  %s/%s/%s\n", accountLabel(p.Account), p.StartMS, p.Method, label, p.Sequence, p.Bytes, p.Polls, field(p.LastEmptyMS), field(p.SeenMS), field(p.TagMS), field(p.BodyMS), field(p.SeenMinusTagMS), p.Append, p.Observe, p.Verify)
	}
	b.WriteString("\nLATENCY DISTRIBUTIONS • ms, nearest-rank percentiles of successful observations\noperation / parallel / payload  ok/failed  min  median  mean  p95  p99  max  stddev  mean absolute successive difference (pairs)\n")
	for _, k := range slices.Sorted(maps.Keys(r.Summaries)) {
		s := r.Summaries[k]
		fmt.Fprintf(&b, "%s  %d/%d", k, s.N, s.Failures)
		if s.N > 0 {
			fmt.Fprintf(&b, "  %.3f  %.3f  %.3f  %.3f  %.3f  %.3f  %.3f", s.Min, s.Median, s.Mean, s.P95, s.P99, s.Max, s.StdDev)
			if s.DeltaPairs > 0 {
				fmt.Fprintf(&b, "  %.3f (%d)", s.MeanAbsDelta, s.DeltaPairs)
			} else {
				b.WriteString("  - (0)")
			}
		}
		b.WriteByte('\n')
	}
	b.WriteString("\nTCP SOCKETS • snapshots at connect and close\nconnection  phase  account  worker/parallel  remote  run ms  TLS socket TX/RX B  kernel RTT/variation/RTO us  cwnd/unacked segments  MSS/MTU B  total retransmissions\n")
	for _, v := range r.Sockets {
		fmt.Fprintf(&b, "%d  %s  %s  %d/%d  %s  %.3f  %d/%d", v.ID, v.When, accountLabel(v.Account), v.Worker, v.Parallel, v.Remote, v.EndMS, v.TX, v.RX)
		if v.TCP == nil {
			fmt.Fprintf(&b, "  %s", v.TCPStatus)
		} else {
			q := v.TCP
			fmt.Fprintf(&b, "  %d/%d/%d  %d/%d  %d/%d  %d", q.RTTus, q.VariationUS, q.RTOus, q.CongestionWindowSegments, q.Unacked, q.MSS, q.PathMTU, q.Retransmissions)
		}
		b.WriteByte('\n')
	}
	b.WriteString("\nRAW OPERATIONS • one line per sample\nend ms  phase  account  parallel/worker  payload/message B  ms  TLS socket TX/RX B  result\n")
	for _, s := range r.Samples {
		fmt.Fprintf(&b, "%.3f  %s  %s  %d/%d  %d/%d  %.3f  %d/%d  %s\n", s.EndMS, s.Phase, accountLabel(s.Account), s.Parallel, s.Worker, s.PayloadBytes, s.MessageBytes, s.MS, s.WireTX, s.WireRX, s.Result)
	}
	b.WriteString("\nMeasurement scope\nSEARCH brackets independent visibility. IDLE records arrival of EXISTS. Negative seen-minus-tag means the reader observed the publication first. APPEND confirmation, durable storage commit and verified delivery are distinct. The provider's internal commit time, global limits, provider-side packet loss and cross-host one-way delay are unavailable from these endpoints. Socket counts include TLS and exclude TCP/IP headers. Counters are per sampled operation and may overlap. The transfer rows bound the exact bulk interval. A short probe can straddle its end. Short concurrency sweeps report attained rates at the recorded load. Same-device echo uses two mailbox legs on this device. Remote RTT requires an independent Linux peer.\n")
	return b.String()
}
