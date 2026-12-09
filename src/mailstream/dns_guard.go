package mailstream

import "time"

// A deliberately downward-only safety guard. The configured ceiling is not
// evidence of resolver capacity. Repeated latency inflation, physical failures,
// or absence of authenticated responses cuts offered traffic rather than
// racing more paths. Rates are never raised during this connection.
type hybridDNSGuard struct {
	at time.Time
	attempts, errors uint64
	readBaseline, controlBaseline int64
	bad int
}

func (g *hybridDNSGuard) observe(now time.Time, s AuxiliaryStatus) int {
	rate := s.WireQPSLimit
	if rate <= 0 {
		return 0
	}
	errors := s.Timeouts + s.SocketErrors + s.DNSErrors + s.InvalidReplies
	if g.at.IsZero() {
		g.at, g.attempts, g.errors = now, s.WireAttempts, errors
		g.readBaseline, g.controlBaseline = s.AuthReadRTTMS, s.AuthControlRTTMS
		return rate
	}
	if now.Sub(g.at) < time.Second {
		return rate
	}
	attempts, failures := s.WireAttempts-g.attempts, errors-g.errors
	g.at, g.attempts, g.errors = now, s.WireAttempts, errors
	if s.AuthReadRTTMS > 0 && (g.readBaseline == 0 || s.AuthReadRTTMS < g.readBaseline) {
		g.readBaseline = s.AuthReadRTTMS
	}
	if s.AuthControlRTTMS > 0 && (g.controlBaseline == 0 || s.AuthControlRTTMS < g.controlBaseline) {
		g.controlBaseline = s.AuthControlRTTMS
	}
	inflated := func(current, baseline int64) bool {
		return baseline > 0 && current >= baseline+100 && current*2 >= baseline*3
	}
	silent := s.AuthenticatedAgeMS >= hybridDNSSilence.Milliseconds()
	loss := failures >= 3 && failures*4 >= max(1, attempts)
	delay := inflated(s.AuthReadRTTMS, g.readBaseline) || inflated(s.AuthControlRTTMS, g.controlBaseline)
	if silent || loss || delay {
		g.bad++
	} else {
		g.bad = 0
	}
	if silent || g.bad >= 2 {
		g.bad = 0
		return max(8, rate/2)
	}
	return rate
}
