// Package pathdiag exposes read-only socket observations. It never sets socket
// options or selects a provider endpoint. Addresses are actual socket tuples,
// not DNS guesses. Exported diagnostics are private operational data.
package pathdiag

import (
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"time"
)

var nextID atomic.Uint64
var processStartedNS = time.Now().UnixNano()

type Connection struct {
	ID                    uint64 `json:"connection_id"`
	PID                   int    `json:"pid"`
	ProcessStartedNS      int64  `json:"process_started_unix_ns"`
	RequestedPin          string `json:"requested_pin,omitempty"`
	Local                 string `json:"local,omitempty"`
	Peer                  string `json:"peer,omitempty"`
	DialMode              string `json:"dial_mode"`
	StartedNS             int64  `json:"started_unix_ns"`
	DialUS                int64  `json:"dial_us"`
	TLSUS                 int64  `json:"tls_us"`
	GreetingUS            int64  `json:"greeting_us"`
	LoginUS               int64  `json:"login_us"`
	CapabilityUS          int64  `json:"capability_us"`
	LoginIncludesGreeting bool   `json:"login_includes_greeting,omitempty"`
}

type TCP struct {
	RTTUS             uint32 `json:"rtt_us"`
	RTOUS             uint32 `json:"rto_us"`
	LocalAckTimeoutUS uint32 `json:"local_ack_timeout_us"`
	NotSentBytes      uint32 `json:"notsent_bytes"`
	RTTVarUS          uint32 `json:"rttvar_us"`
	MinRTTUS          uint32 `json:"min_rtt_us"`
	Unacked           uint32 `json:"unacked"`
	TotalRetrans      uint32 `json:"total_retrans"`
	SegmentsIn        uint32 `json:"segments_in"`
	SegmentsOut       uint32 `json:"segments_out"`
	NoDelay           *bool  `json:"tcp_nodelay,omitempty"`
}

// Only valid IP socket tuples are exported; custom dialers may use arbitrary
// address strings containing application data.
func tuple(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	p, err := netip.ParseAddrPort(addr.String())
	if err != nil {
		return ""
	}
	return p.String()
}

func New(raw net.Conn, start time.Time, pin string) Connection {
	mode := "configured_host"
	requested := ""
	if ip, e := netip.ParseAddr(pin); e == nil {
		mode = "pinned"
		requested = ip.String()
	}
	return Connection{ID: nextID.Add(1), PID: os.Getpid(), ProcessStartedNS: processStartedNS, RequestedPin: requested, Local: tuple(raw.LocalAddr()), Peer: tuple(raw.RemoteAddr()), DialMode: mode, StartedNS: start.UnixNano(), DialUS: time.Since(start).Microseconds()}
}

type Noop struct {
	StartedNS  int64 `json:"started_unix_ns"`
	DurationUS int64 `json:"duration_us"`
	OK         bool  `json:"ok"`
}
