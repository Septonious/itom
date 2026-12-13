package main

import (
	"context"
	"errors"
	"net"
	"strconv"

	"itom.local/core/relay"
	"itom.local/core/servercfg"
	"itom.local/core/tunnel"
	"itom.local/core/wire"
)

func serveFixture(ctx context.Context, cfg servercfg.Config, dir, origin, echo, packetTarget string, encrypted bool) error {
	if encrypted {
		return serveEncryptedFixture(ctx, cfg, dir, origin, echo, packetTarget)
	}
	return tunnel.ServeManaged(ctx, cfg, dir, nil, func(call context.Context, _ servercfg.User, target wire.Connect) (*net.TCPConn, bool, error) {
		address := net.JoinHostPort(target.Host, strconv.Itoa(int(target.Port)))
		for _, allowed := range []struct{ virtual, actual string }{{"203.0.113.80", origin}, {"203.0.113.80", echo}} {
			_, port, _ := net.SplitHostPort(allowed.actual)
			if target.Host == allowed.virtual && strconv.Itoa(int(target.Port)) == port {
				address = allowed.actual
			}
		}
		if address != origin && address != echo {
			return nil, true, errors.New("fixture target denied")
		}
		conn, err := (&net.Dialer{}).DialContext(call, "tcp", address)
		if err != nil {
			return nil, true, err
		}
		return conn.(*net.TCPConn), true, nil
	})
}

// Paired QUIC endpoints over UDP, same tunnel server and native
// TCP frontend. Only this fixture can dial its generated loopback origins.
func serveEncryptedFixture(ctx context.Context, cfg servercfg.Config, dir, origin, echo, packetTarget string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ln, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer ln.Close()
	rc, e := relay.SetAddresses(relay.Config{}, ln.LocalAddr().String(), ln.LocalAddr().String())
	if e != nil {
		return e
	}
	export, e := relay.Export(rc)
	if e != nil {
		return e
	}
	d, e := relay.New(export)
	if e != nil {
		return e
	}
	defer d.Close()
	done := make(chan error, 1)
	go func() {
		done <- relay.ServeWithDial(ctx, rc, ln, func(call context.Context, network, address string) (net.Conn, error) {
			host, port, e := net.SplitHostPort(address)
			if e != nil {
				return nil, e
			}
			if host == "203.0.113.80" {
				address = net.JoinHostPort("127.0.0.1", port)
			}
			tcpAllowed := network == "tcp" && (address == origin || address == echo)
			udpAllowed := network == "udp" && packetTarget != "" && address == packetTarget
			if !tcpAllowed && !udpAllowed {
				return nil, errors.New("fixture relay target denied")
			}
			return (&net.Dialer{}).DialContext(call, network, address)
		})
	}()
	e = tunnel.ServeManagedWithExit(ctx, cfg, dir, nil, nil, d)
	cancel()
	return errors.Join(e, <-done)
}
