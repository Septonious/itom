package main

import (
	"context"
	"errors"
	"itom.local/qualification/internal/propagation"
	"net"
	"strconv"
	"time"

	"itom.local/core/datagram"
	"itom.local/core/relay"
	"itom.local/core/servercfg"
	"itom.local/core/tunnel"
	"itom.local/core/wire"
)

func serveFixture(ctx context.Context, cfg servercfg.Config, dir, origin, echo, packetTarget string, encrypted bool, exitRTT time.Duration) error {
	if encrypted {
		return serveEncryptedFixture(ctx, cfg, dir, origin, echo, packetTarget, exitRTT)
	}
	if packetTarget != "" {
		return tunnel.ServeManagedWithRoute(ctx, cfg, dir, nil, nil, fixtureTargets{origin, echo, packetTarget})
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

// Paired TLS endpoints over TCP, same tunnel server and native
// TCP frontend. Only this fixture can dial its generated loopback origins.
func serveEncryptedFixture(ctx context.Context, cfg servercfg.Config, dir, origin, echo, packetTarget string, exitRTT time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer ln.Close()
	if exitRTT > 0 {
		// Stamp ciphertext on both directions of the existing TLS link.
		// Includes setup, application traffic and the authenticated challenge.
		link := &propagation.Link{Schedule: func(_ int, _ bool) time.Time {
			return time.Now().Add(exitRTT / 2)
		}}
		ln = link.Listen(ctx, ln)
	}
	rc, e := relay.SetAddresses(relay.Config{}, ln.Addr().String(), ln.Addr().String())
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
	done := make(chan error, 1)
	go func() {
		done <- relay.ServeWithDial(ctx, rc, ln, fixtureTargets{origin, echo, packetTarget}.dial)
	}()
	e = tunnel.ServeManagedWithExit(ctx, cfg, dir, nil, nil, d)
	cancel()
	return errors.Join(e, <-done)
}

// Support the very same loopback targets without the paired TLS relay.
type fixtureTargets struct{ origin, echo, packetTarget string }

func (f fixtureTargets) RouteMode() string                    { return "direct" }
func (f fixtureTargets) NegotiationCounts() map[string]uint64 { return nil }
func (f fixtureTargets) Dial(ctx context.Context, target string, direct func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
	if target == relay.RTTTarget {
		return direct(ctx, target)
	}
	return datagram.Open(ctx, target, f.dial)
}
func (f fixtureTargets) dial(call context.Context, network, address string) (net.Conn, error) {
	origin, echo, packetTarget := f.origin, f.echo, f.packetTarget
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
}
