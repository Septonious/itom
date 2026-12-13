package tunnel

import (
	"context"
	"itom.local/core/datagram"
	"itom.local/mailstream"
	"net"
)

// ExitRoute is a narrow egress-only boundary; no mailbox or session state is
// carried across it. Implementations retain ownership of their live streams.
type ExitRoute interface {
	Dial(context.Context, string, func(context.Context, string) (net.Conn, error)) (net.Conn, error)
	NegotiationCounts() map[string]uint64
	RouteMode() string
}

func dialUserExit(ctx context.Context, network, address string, upstream ExitRoute) (net.Conn, error) {
	if network != "tcp" {
		return nil, mailstream.ErrProtocol
	}
	direct := func(ctx context.Context, target string) (net.Conn, error) {
		return datagram.Open(ctx, target, mailstream.PublicDial)
	}
	if upstream == nil {
		return direct(ctx, address)
	}
	return upstream.Dial(ctx, address, direct)
}
