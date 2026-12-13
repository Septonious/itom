package tunnel

import (
	"context"
	"itom.local/core/datagram"
	"itom.local/core/routepolicy"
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
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, mailstream.ErrProtocol
	}
	dest, name, err := routepolicy.SplitHost(host)
	if err != nil {
		return nil, mailstream.ErrProtocol
	}
	if name != "" {
		address = net.JoinHostPort(dest, port)
	}
	direct := func(ctx context.Context, target string) (net.Conn, error) {
		return datagram.Open(ctx, target, mailstream.PublicDial)
	}
	if upstream == nil {
		return direct(ctx, address)
	}
	if r, ok := upstream.(interface {
		DialNamed(context.Context, string, string, func(context.Context, string) (net.Conn, error)) (net.Conn, error)
	}); ok && name != "" {
		return r.DialNamed(ctx, address, name, direct)
	}
	return upstream.Dial(ctx, address, direct)
}
