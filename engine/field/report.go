package field

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Report contains only operator-safe metadata. The event order and missing
// measurements are preserved even when the exchange stops early.
type Report struct {
	Trial, Revision, Direction, Status string
	Setup, Armed, Wall                 time.Duration
	Sent, Fetched, Consumed, Reads     int
	Retained                           uint64
	Unconfirmed, NoReceipt             int
	Samples                            []Sample
}

type Sample struct {
	Sequence, Payload, Reply, Literal int
	Append, RTT                       time.Duration
}

func ms(d time.Duration) string {
	if d <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.3f", float64(d)/float64(time.Millisecond))
}

func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "ITOM Stage II • one account • %s first • %s\nBuild %s\nTrial %s\n", r.Direction, r.Status, r.Revision, r.Trial)
	fmt.Fprintf(&b, "Setup / armed / total ms  %s / %s / %s\n", ms(r.Setup), ms(r.Armed), ms(r.Wall))
	fmt.Fprintf(&b, "Account A1 • serial paired • 10 s deadline • late >200 ms\n")
	fmt.Fprintf(&b, "payload B   attempts/replies/lost/late   min/median/p95/p99/max ms\n")
	for _, size := range []int{0, 64, 1400, 16384, maxPayload} {
		attempts, late := 0, 0
		var samples []time.Duration
		for _, s := range r.Samples {
			if size != 0 && s.Payload != size {
				continue
			}
			attempts++
			if s.RTT > 0 {
				samples = append(samples, s.RTT)
			}
			if s.RTT > target {
				late++
			}
		}
		label := fmt.Sprint(size)
		if size == 0 {
			label = "all"
		}
		n := len(samples)
		fmt.Fprintf(&b, "%s  %d/%d/%d/%d", label, attempts, n, attempts-n, late)
		if n > 0 {
			slices.Sort(samples)
			for _, p := range []int{1, 50, 95, 99, 100} {
				b.WriteString("  " + ms(samples[(n*p-1)/100]))
			}
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "Planned %d • receiver verified %d B • reads %d\n", rounds, r.Consumed, r.Reads)
	fmt.Fprintf(&b, "Exchange literals sent/fetched %d/%d B • ledger retained %d B • no tag %d • no receipt %d\n", r.Sent, r.Fetched, r.Retained, r.Unconfirmed, r.NoReceipt)
	b.WriteString("seq  sent/reply B  literal B  APPEND elapsed ms  ready-to-receipt ms\n")
	for _, s := range r.Samples {
		fmt.Fprintf(&b, "%d  %d/%d  %d  %s  %s\n", s.Sequence, s.Payload, s.Reply, s.Literal, ms(s.Append), ms(s.RTT))
	}
	b.WriteString("Includes disk reservation, verified IMAP reads and reply handling. Last phone control has no return receipt. No VPN traffic or throughput verdict.")
	return b.String()
}
