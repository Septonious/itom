package mailstream

import "time"

// At 40 small writes/s a flow never has a 32 ms quiet gap. Accumulating its
// entire lifetime as a single TLS burst demotes 66-byte messages at 1.55 s,
// after which the 250 ms bulk cooldown never clears. Renew the small-write
// budget only for a demonstrably sparse half second. High-rate streams and
// framing trailers still need the ordinary quiet gap.
type pacedWrites struct {
	start   time.Time
	records uint8
}

func (p *pacedWrites) restart(now time.Time, gap time.Duration, used int) bool {
	if gap > streamBurstQuiet || p.start.IsZero() ||
		(now.Sub(p.start) >= 500*time.Millisecond && used <= 4096 && p.records <= 24) {
		p.start, p.records = now, 1
		return true
	}
	if p.records < 25 {
		p.records++
	}
	return false
}
