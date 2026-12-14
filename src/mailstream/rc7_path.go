package mailstream

import (
	"itom.local/mailstream/pathdiag"
	"time"
)

// Snapshot the real role socket, not the configured dial IP or the account's
// aggregated delivery RTT. No new commands are sent. The connection ID changes
// whenever the underlying socket is replaced, even if the peer stays the same.
type RolePath struct {
	Role       string              `json:"role"`
	Connection pathdiag.Connection `json:"connection"`
	InitialTCP *pathdiag.TCP       `json:"tcp_after_login,omitempty"`
	CurrentTCP *pathdiag.TCP       `json:"tcp_at_sample,omitempty"`
	LastNoop   *pathdiag.Noop      `json:"last_noop,omitempty"`
}

func (p *mailPipe) recordNoop(start time.Time, err error) {
	p.lastNoop.Store(&pathdiag.Noop{StartedNS: start.UnixNano(), DurationUS: time.Since(start).Microseconds(), OK: err == nil})
}
func (p *mailPipe) pathSnapshot(role string) RolePath {
	return RolePath{Role: role, Connection: p.path, InitialTCP: p.initialTCP, LastNoop: p.lastNoop.Load()}
}
