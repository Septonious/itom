package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"

	"github.com/Septonious/multidns/transport/v4/wire"
	"github.com/miekg/dns"
)

var errInvalidReply = errors.New("invalid authenticated DNS reply")
var errSocketProtection = errors.New("socket protection failed")

type dnsFailure struct{ code int }

func (e dnsFailure) Error() string { return "DNS " + dns.RcodeToString[e.code] }
func failureKind(err error) string {
	var de dnsFailure
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case errors.As(err, &de):
		return "dns"
	case errors.Is(err, errInvalidReply):
		return "invalid"
	default:
		return "socket"
	}
}
func (c *Client) recordFailure(err error) {
	if errors.Is(err, errLocalDNSPacing) {
		return
	}
	switch failureKind(err) {
	case "timeout":
		c.timeouts.Add(1)
	case "dns":
		c.dnsErrors.Add(1)
	case "invalid":
		c.invalidReplies.Add(1)
		if c.Profile.ProtocolVersion == 4 {
			switch {
			case errors.Is(err, wire.ErrReplay):
				c.replayReplies.Add(1)
			case errors.Is(err, wire.ErrPacket):
				c.invalidEnvelopes.Add(1)
			default:
				c.invalidDNS.Add(1)
			}
		}
	default:
		c.socketErrors.Add(1)
	}
}
func failureSummary(err error) string {
	if err == nil {
		return ""
	}
	var de dnsFailure
	if errors.As(err, &de) {
		return de.Error()
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() {
		return "DNS exchange timed out"
	}
	if errors.Is(err, errInvalidReply) {
		return "Invalid authenticated reply"
	}
	return fmt.Sprint(err)
}

// These counts classify local reply rejection; they are not packet-loss rates.
type invalidReplyStats struct {
	Replay   uint64 `json:"replay"`
	Envelope uint64 `json:"envelope"`
	Other    uint64 `json:"dns_or_other"`
}

func (c *Client) invalidReplyStats() invalidReplyStats {
	return invalidReplyStats{Replay: c.replayReplies.Load(), Envelope: c.invalidEnvelopes.Load(), Other: c.invalidDNS.Load()}
}

// Record bounded error categories rather than raw socket addresses or payloads.
func (c *Client) noteSocketError(err error) {
	if err == nil || errors.Is(err, net.ErrClosed) || errors.Is(err, context.Canceled) {
		return
	}
	kind := "other"
	var ne net.Error
	switch {
	case errors.Is(err, errSocketProtection):
		kind = "socket_protection_failed"
	case errors.Is(err, syscall.ENETUNREACH):
		kind = "network_unreachable"
	case errors.Is(err, syscall.EHOSTUNREACH):
		kind = "host_unreachable"
	case errors.Is(err, syscall.ECONNREFUSED):
		kind = "connection_refused"
	case errors.Is(err, syscall.ECONNRESET):
		kind = "connection_reset"
	case errors.Is(err, syscall.EPIPE):
		kind = "broken_pipe"
	case errors.Is(err, syscall.ENOBUFS):
		kind = "no_buffer_space"
	case errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM):
		kind = "permission_denied"
	case errors.As(err, &ne) && ne.Timeout():
		kind = "socket_timeout"
	}
	c.lastSocketError.Store(&kind)
}

// FeedbackFailureKind exposes only bounded error categories, never addresses.
func FeedbackFailureKind(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errLocalDNSPacing) {
		return "local_pacing"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	return failureKind(err)
}
