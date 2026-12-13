//go:build linux

package mobile

import (
	"bytes"
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/proxy"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

// Retain the native dialer's protect callback and both default addresses.
// Only the two resolver endpoints are mapped to local UDP fixtures.
func bindFixtureResolvers(t *testing.T, c *Client) {
	t.Helper()
	if c.resolver.settings != defaultDNSSettings() || c.resolver.settings.ITOMFallback {
		t.Fatal("wrong DNS defaults")
	}
	direct := c.resolver.direct
	address := udpResolver(t, func(q []byte) []byte {
		var m dnsmessage.Message
		if m.Unpack(q) != nil || len(m.Questions) != 1 || m.Questions[0].Name.String() != "paired.test." && m.Questions[0].Name.String() != "socks.test." {
			return nil
		}
		m.Response = true
		m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: m.Questions[0].Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 10}, Body: &dnsmessage.AResource{A: [4]byte{203, 0, 113, 80}}}}
		b, _ := m.Pack()
		return b
	})
	c.resolver.direct = func(ctx context.Context, network, target string) (net.Conn, error) {
		if network != "udp" || (target != "31.131.251.83:53" && target != "185.22.234.229:53") {
			return nil, errors.New("unexpected DNS destination")
		}
		return direct(ctx, network, address)
	}
	c.resolver.tunnel = forbiddenTunnel(t)
}

func verifyPairedFieldFlows(t *testing.T, c *Client, app *stack.Stack) {
	t.Helper()
	for _, auth := range []*proxy.Auth{nil, {User: "local-test", Password: "wrong"}} {
		dialer, err := proxy.SOCKS5("tcp", c.listener.Addr().String(), auth, proxy.Direct)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(c.ctx, 2*time.Second)
		conn, err := dialer.(proxy.ContextDialer).DialContext(ctx, "tcp", "203.0.113.80:443")
		cancel()
		if conn != nil {
			conn.Close()
		}
		if err == nil {
			t.Fatal("SOCKS authentication was not enforced")
		}
	}
	// A client using explicit SOCKS CONNECT to a third DNS server must get
	// local DNS service too. No mail OPEN, even with an active paired exit.
	authenticated, err := proxy.SOCKS5("tcp", c.listener.Addr().String(), &proxy.Auth{User: "local-test", Password: "loopback-only"}, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	before := c.trafficSnapshot()
	q, _ := dnsQuestion("socks.test")
	queryCtx, cancel := context.WithTimeout(c.ctx, 2*time.Second)
	defer cancel()
	reply, err := dnsSocketExchange(queryCtx, authenticated.(proxy.ContextDialer).DialContext, "tcp", "192.0.2.1:53", q)
	ips, _ := dnsAddresses(reply)
	after := c.trafficSnapshot()
	if err != nil || len(ips) != 1 || !fakePrefix.Contains(ips[0]) ||
		after.OpenAttempts != before.OpenAttempts || after.DNSIMAPFallback ||
		after.DNSPrimaryWins+after.DNSBackupWins != before.DNSPrimaryWins+before.DNSBackupWins+1 {
		t.Fatal("SOCKS port 53 bypassed direct DNS", err, after)
	}
	// Request an A record through TUN, then use the synthetic IP for
	// multiple differently sized datagrams on a single connected endpoint.
	open := func(addr [4]byte, port uint16) *gonet.UDPConn {
		conn, err := gonet.DialUDP(app, nil, &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4(addr), Port: port}, ipv4.ProtocolNumber)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		return conn
	}
	dns := open([4]byte{172, 19, 0, 2}, 53)
	defer dns.Close()
	query := dnsmessage.Message{Header: dnsmessage.Header{ID: 91, RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("paired.test."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}}
	b, err := query.Pack()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = dns.Write(b); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	n, err := dns.Read(buf)
	var answer dnsmessage.Message
	if err != nil || answer.Unpack(buf[:n]) != nil || answer.ID != 91 || len(answer.Answers) != 1 {
		t.Fatalf("paired DNS reply %v %v", err, answer.RCode)
	}
	resource, ok := answer.Answers[0].Body.(*dnsmessage.AResource)
	if !ok || resource.A[0] != 198 {
		t.Fatal("missing synthetic address")
	}
	socket := open(resource.A, 443)
	defer socket.Close()
	for i, size := range []int{1, 64, 512, 1400, 17} {
		data := bytes.Repeat([]byte{byte(i + 1)}, size)
		if _, err = socket.Write(data); err != nil {
			t.Fatal(err)
		}
		n, err = socket.Read(buf)
		if err != nil || !bytes.Equal(data, buf[:n]) {
			t.Fatalf("UDP %d bytes got %d: %v", size, n, err)
		}
	}
	s := c.trafficSnapshot()
	if s.UDPVPN != 1 || s.UDPDirect != 0 || s.UDPFailures != 0 {
		t.Fatal("wrong datagram route", s)
	}
	t.Log("verified SOCKS refusal, direct DNS from authenticated SOCKS and TUN and UDP through paired QUIC exit")
}
