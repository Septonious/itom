package mobile

import (
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/core/adapter"
	"itom.local/core/datagram"
	"itom.local/core/routepolicy"
	"itom.local/core/wire"
)

func (c *Client) handleUDP(conn adapter.UDPConn) {
	id := conn.ID()
	if id.LocalPort == 53 {
		c.dnsWorker(conn, func() { c.udpDNS(conn) })
		return
	}
	if c.udpSlots == nil {
		c.traffic.udpBlocked.Add(1)
		conn.Close()
		return
	}
	// UDP is a subset of the existing application worker budget. DNS keeps
	// its independent reserve even during a flood of short associations.
	c.worker(conn, func() {
		select {
		case c.udpSlots <- struct{}{}:
			defer func() { <-c.udpSlots }()
		default:
			c.traffic.udpRefused.Add(1)
			return
		}
		c.forwardDatagrams(conn, wire.Connect{Host: id.LocalAddress.String(), Port: id.LocalPort})
	})
}

func (c *Client) forwardDatagrams(conn net.Conn, target wire.Connect) {
	ctx, cancel := context.WithTimeout(c.ctx, 15*time.Second)
	defer cancel()
	dest, route, hint, err := c.resolveRoute(ctx, target)
	if err != nil || route != "VPN" && route != "DIRECT" {
		c.traffic.udpBlocked.Add(1)
		return
	}
	ip, err := netip.ParseAddr(dest.Host)
	if err != nil || !ip.Is4() || dest.Port == 0 {
		c.traffic.udpBlocked.Add(1)
		return
	}
	var peer io.ReadWriteCloser
	if route == "VPN" {
		pool := c.admissionPool()
		if pool == nil {
			c.traffic.udpFailures.Add(1)
			return
		}
		dest.Host, err = datagram.Host(ip)
		if err == nil {
			dest.Host, err = routepolicy.NamedHost(dest.Host, hint)
		}
		if err != nil {
			c.traffic.udpBlocked.Add(1)
			return
		}
		peer, _, err = pool.Open(ctx, dest)
	} else {
		peer, err = c.dialer.DialContext(ctx, "udp4", net.JoinHostPort(dest.Host, strconv.Itoa(int(dest.Port))))
	}
	cancel()
	if err != nil || peer == nil {
		c.traffic.udpFailures.Add(1)
		return
	}
	if route == "VPN" {
		c.traffic.udpVPN.Add(1)
	} else {
		c.traffic.udpDirect.Add(1)
	}
	datagram.Bridge(c.ctx, conn, peer, route == "VPN", func(upload bool, n int) {
		if upload {
			c.up.Add(uint64(n))
		} else {
			c.down.Add(uint64(n))
		}
	})
}
