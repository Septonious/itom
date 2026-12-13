package mobile

import (
	"context"
	"errors"
	"net/netip"

	"itom.local/core/socks"
	"itom.local/core/wire"
)

// One policy path for TCP, loopback SOCKS and TUN datagrams.
func (c *Client) resolveRoute(ctx context.Context, target wire.Connect) (wire.Connect, string, string, error) {
	if ip, e := netip.ParseAddr(target.Host); e == nil {
		if !ip.Is4() {
			c.traffic.ipv6Blocked.Add(1)
			c.traffic.openBlocked.Add(1)
			return wire.Connect{}, "", "", errors.New("IPV6_BLOCKED")
		}
		if fakePrefix.Contains(ip) {
			name, e := c.dns.name(ip)
			if e != nil {
				return wire.Connect{}, "", "", e
			}
			target.Host = name
		}
	}
	var hint string
	originalHost := target.Host
	ip, _ := netip.ParseAddr(originalHost)
	route := c.route(originalHost, ip)
	if route != "VPN" && route != "DIRECT" {
		c.traffic.openBlocked.Add(1)
		return wire.Connect{}, "", "", socks.OpenError{Code: wire.ReasonPolicy}
	}
	// Apply domain rules BEFORE substituting the resolver's address. Synthetic
	// DNS keeps this name association stable when multiple domains share an IP.
	if c.resolver != nil {
		if _, err := netip.ParseAddr(target.Host); err != nil {
			addresses, err := c.resolver.lookup(ctx, target.Host)
			if err != nil {
				return wire.Connect{}, "", "", err
			}
			if len(addresses) == 0 {
				return wire.Connect{}, "", "", errors.New("DNS_NO_ADDRESS")
			}
			target.Host = addresses[0].String()
			hint = originalHost
			if c.routing != nil {
				route = c.route(originalHost, addresses[0])
			}
		}
	}
	if c.routing != nil && c.resolver == nil && !ip.IsValid() {
		return wire.Connect{}, "", "", errors.New("ROUTING_RESOLVER_MISSING")
	}
	return target, route, hint, nil
}
