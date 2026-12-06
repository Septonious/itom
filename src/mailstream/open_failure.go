package mailstream

import (
	"context"
	"errors"
	"net"
	"os"
)

// Fixed exit CONNECT acknowledgement reasons. The RC7 ITM3 stream RESET
// remains unchanged until the authenticated protocol migration.
// No destination, credential, or raw remote error is transmitted.
type OpenFailureReason uint64

const (
	OpenFailurePolicy OpenFailureReason = iota + 1
	OpenFailureDNS
	OpenFailureConnect
	OpenFailureTimeout
	OpenFailureCanceled
	OpenFailureOther
	OpenFailureRelayDial
	OpenFailureRelayTLS
	OpenFailureRelaySetup
	OpenFailureRelayCooldown
)

var (
	ErrExitRelayDial     = errors.New("MAILSTREAM_EXIT_RELAY_DIAL")
	ErrExitRelayTLS      = errors.New("MAILSTREAM_EXIT_RELAY_TLS")
	ErrExitRelaySetup    = errors.New("MAILSTREAM_EXIT_RELAY_SETUP")
	ErrExitRelayCooldown = errors.New("MAILSTREAM_EXIT_RELAY_COOLDOWN")
)

// Classify before generic ErrClosed/ErrAuth wrappers obscure the cause.
func ClassifyOpenFailure(err error, expired bool, ctxErr error) OpenFailureReason {
	var ne net.Error
	switch {
	case expired, errors.Is(ctxErr, context.DeadlineExceeded):
		return OpenFailureTimeout
	case errors.Is(ctxErr, context.Canceled), errors.Is(err, context.Canceled):
		return OpenFailureCanceled
	case errors.Is(err, ErrExitRelayTLS):
		return OpenFailureRelayTLS
	case errors.Is(err, ErrExitRelayDial):
		return OpenFailureRelayDial
	case errors.Is(err, ErrExitRelaySetup):
		return OpenFailureRelaySetup
	case errors.Is(err, ErrExitRelayCooldown):
		return OpenFailureRelayCooldown
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return OpenFailureTimeout
	case errors.Is(err, ErrExitPolicy):
		return OpenFailurePolicy
	case errors.Is(err, ErrExitDNS):
		return OpenFailureDNS
	case errors.Is(err, ErrExitConnect):
		return OpenFailureConnect
	default:
		return OpenFailureOther
	}
}
