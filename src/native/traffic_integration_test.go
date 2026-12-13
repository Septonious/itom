//go:build linux

package mobile

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/proxy"
	"golang.org/x/sys/unix"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/link/fdbased"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

type trafficHost struct{}

func (trafficHost) Protect(int) bool     { return true }
func (trafficHost) DNS() string          { return `["127.0.0.1"]` }
func (trafficHost) Lookup(string) string { return `["127.0.0.1"]` }
func (trafficHost) Route(string) string  { return "VPN" }
func (trafficHost) Startup(string) bool  { return true }

// Launched by the core's real LOGIN/SELECT/standing-server fixture. No native
// transport, crypto, exit bridge or application copy path is substituted.
// The datagram pair carries raw IPv4 packets, as an unprivileged TUN surrogate.
func TestRealNativeClientProcessHelper(t *testing.T) {
	input := os.Getenv("ITOM_NATIVE_TEST_CONFIG")
	if input == "" {
		return
	}
	raw, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(string(raw), os.Getenv("ITOM_NATIVE_TEST_STATE"), trafficHost{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if os.Getenv("ITOM_NATIVE_TEST_PAIRED") == "1" {
		bindFixtureResolvers(t,c)
	}
	defer func() {
		if t.Failed() {
			_ = os.WriteFile(os.Getenv("ITOM_NATIVE_TEST_EVIDENCE"), []byte(c.Diagnostics()), 0600)
		}
	}()
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(os.Getenv("ITOM_NATIVE_TEST_HTTPS_ROOT"))
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("HTTPS trust", err)
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM|unix.SOCK_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Attach(pair[0]); err != nil {
		unix.Close(pair[1])
		t.Fatal(err)
	}
	defer unix.Close(pair[1])
	link, err := fdbased.New(&fdbased.Options{FDs: []int{pair[1]}, MTU: 1500})
	if err != nil {
		t.Fatal(err)
	}
	app := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
	defer app.Close()
	if e := app.CreateNIC(1, link); e != nil {
		t.Fatal(e)
	}
	if e := app.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: tcpip.AddressWithPrefix{Address: tcpip.AddrFrom4([4]byte{172, 19, 0, 10}), PrefixLen: 24}}, stack.AddressProperties{}); e != nil {
		t.Fatal(e)
	}
	app.SetRouteTable([]tcpip.Route{{Destination: headerIPv4EmptySubnet(), NIC: 1}})
	verifyReusedTUNDNSAssociation(t, app)
	var auth *proxy.Auth
    expectedRoute := "direct"
    if os.Getenv("ITOM_NATIVE_TEST_PAIRED") == "1" {
        expectedRoute = "exit"
        auth = &proxy.Auth{User:"local-test",Password:"loopback-only"}
        verifyPairedFieldFlows(t,c,app)
    }
    socks, err := proxy.SOCKS5("tcp", c.listener.Addr().String(), auth, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"socks", "tun"} {
		tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "example.com"}, TLSHandshakeTimeout: 1500 * time.Millisecond, ResponseHeaderTimeout: 1500 * time.Millisecond}
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			if mode == "socks" {
				return socks.(proxy.ContextDialer).DialContext(ctx, "tcp", "203.0.113.80:443")
			}
			return gonet.DialContextTCP(ctx, app, tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4([4]byte{203, 0, 113, 80}), Port: 443}, ipv4.ProtocolNumber)
		}
		hc := &http.Client{Transport: tr, Timeout: 5 * time.Second}
		for _, size := range []int{4096, 128 << 10} {
			payload := bytes.Repeat([]byte{37}, size)
			resp, e := hc.Post("https://example.com/", "application/octet-stream", bytes.NewReader(payload))
			if e != nil {
				t.Fatalf("%s size=%d HTTP: %v diagnostics=%s", mode, size, e, c.Diagnostics())
			}
			got, e := io.ReadAll(resp.Body)
			resp.Body.Close()
			if e != nil || !bytes.Equal(got, payload) {
				t.Fatalf("%s size=%d body=%d err=%v diagnostics=%s", mode, size, len(got), e, c.Diagnostics())
			}
		}
		if auth == nil { verifyNativeDNSAndSocketBurst(t, c, tr) }
		tr.CloseIdleConnections()
	}
	var stats map[string]any
	if err = json.Unmarshal([]byte(c.Snapshot()), &stats); err != nil {
		t.Fatal(err)
	}
	if stats["Upload"].(float64) < 2*(4096+128<<10) || stats["Download"].(float64) < 2*(4096+128<<10) {
		t.Fatal("native application counters", stats)
	}
	if stats["GrantNegotiated"] != true || stats["UsableAccounts"].(float64)<2 || stats["ActiveLines"].(float64)<8 || stats["NetworkRebinding"]!=false || stats["MinimumAccountsDegraded"]!=false {
		t.Fatal("live completion did not meet Android readiness",stats["GrantNegotiated"],stats["UsableAccounts"],stats["ActiveLines"],stats["NetworkRebinding"],stats["MinimumAccountsDegraded"])
	}
	progress, ok := stats["Application"].(map[string]any)
	if !ok || progress["AckedPackets"].(float64) == 0 || progress["PayloadBytes"].(float64) < 2*(4096+128<<10) || stats["ControlOutstanding"] == nil {
		t.Fatal("snapshot missing application delivery", progress)
	}
	// Require the production Home RTT through the real IMAP path as well
    // as the separate authenticated startup/control echo.
    deadline:=time.Now().Add(4*time.Second)
    for {
      snapshot:=c.pool.Snapshot()
      p:=snapshot.ExitProbe
      if p.Samples>0 && p.Route==expectedRoute && snapshot.RTTMillis>0 && p.Failure=="" {break}
      if time.Now().After(deadline) {t.Fatalf("real mail-path RTT missing: %+v",p)}
      time.Sleep(50*time.Millisecond)
    }
    if p := c.pool.Probe(); p.Samples == 0 || p.SampledAtMS <= 0 || p.Failure != "" {
        t.Fatalf("authenticated ingress control echo missing: %+v", p)
    }
	if evidence := c.Diagnostics(); !strings.Contains(evidence, `"Session":`) || !strings.Contains(evidence, `"Native":`) {
		t.Fatal("runtime/bridge evidence missing", evidence)
	}
	trace, e := os.ReadFile(filepath.Join(os.Getenv("ITOM_NATIVE_TEST_STATE"), "transport", "transport-trace.jsonl"))
	if e != nil || !bytes.Contains(trace, []byte(`"client_runtime"`)) {
		t.Fatal("running client omitted runtime trace", e)
	}
	// Snapshot the running second process before Close clears this session.
	if os.Getenv("ITOM_NATIVE_TEST_CRASH") != "1" {
		if err = os.WriteFile(os.Getenv("ITOM_NATIVE_TEST_EVIDENCE")+".live",trace,0600); err!=nil {t.Fatal(err)}
	}
	if err = os.WriteFile(os.Getenv("ITOM_NATIVE_TEST_STOP"), []byte("intentional fixture owner shutdown"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("actual native SOCKS and IPv4 TUN HTTPS upload/download integrity passed")
	if os.Getenv("ITOM_NATIVE_TEST_CRASH") == "1" {
		// Real process death bypasses Client.Close and its reservation
		// checkpoint. The next independently launched native process must
		// recover publication debt without trusting an in-memory history.
		if err := unix.Kill(os.Getpid(), unix.SIGKILL); err != nil {
			t.Fatal(err)
		}
	}
}

func headerIPv4EmptySubnet() tcpip.Subnet {
	s, e := tcpip.NewSubnet(tcpip.AddrFrom4([4]byte{}), tcpip.MaskFromBytes([]byte{0, 0, 0, 0}))
	if e != nil {
		panic(e)
	}
	return s
}

// Hold the same idle DNS associations that previously consumed TCP workers,
// alongside background TLS sockets and a speedtest-like HTTPS connection burst.
func verifyNativeDNSAndSocketBurst(t *testing.T, c *Client, base *http.Transport) {
	t.Helper()
	var idle []net.Conn
	defer func() {
		for _, conn := range idle {
			conn.Close()
		}
	}()
	for range 128 {
		a, b := net.Pipe()
		idle = append(idle, b)
		c.handleUDP(dnsAssociation{a})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for range 16 {
		conn, err := base.DialContext(ctx, "tcp", "203.0.113.80:443")
		if err != nil {
			t.Fatal("background connection admission:", err)
		}
		idle = append(idle, conn)
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err = conn.Write([]byte{0x16, 0x03, 0x01}); err != nil {
			t.Fatal("background TLS admission:", err)
		}
	}
	burst := base.Clone()
	burst.TLSHandshakeTimeout = 5 * time.Second
	burst.ResponseHeaderTimeout = 5 * time.Second
	burst.DisableKeepAlives = true
	defer burst.CloseIdleConnections()
	result := make(chan error, 32)
	payload := bytes.Repeat([]byte{0x37}, 16<<10)
	for range 32 {
		go func() {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com/", bytes.NewReader(payload))
			if err != nil {
				result <- err
				return
			}
			response, err := (&http.Client{Transport: burst}).Do(req)
			if err == nil {
				body, e := io.ReadAll(response.Body)
				response.Body.Close()
				err = e
				if err == nil && !bytes.Equal(body, payload) {
					err = fmt.Errorf("burst integrity: got %d bytes", len(body))
				}
			}
			result <- err
		}()
	}
	for range 32 {
		if err := <-result; err != nil {
			t.Fatal("native HTTPS burst under DNS pressure:", err)
		}
	}
	if s := c.trafficSnapshot(); s.TCPWorkerRefusals != 0 {
		t.Fatalf("DNS starved TCP admission: %+v", s)
	}
	t.Log("32 fresh native HTTPS connections passed alongside 16 background sockets and 128 idle DNS association attempts")
}

// The local UDP association can expire without invalidating the application's
// reusable DNS socket. Exercise queued questions and the same five-tuple after
// expiry through the actual IPv4 TUN and gVisor forwarding implementation.
func verifyReusedTUNDNSAssociation(t *testing.T, app *stack.Stack) {
	t.Helper()
	conn, err := gonet.DialUDP(app, &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4([4]byte{172, 19, 0, 10}), Port: 41053}, &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4([4]byte{203, 0, 113, 53}), Port: 53}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for i := 0; i < 3; i++ {
		if i == 2 {
			time.Sleep(150 * time.Millisecond)
		}
		query := dnsmessage.Message{Header: dnsmessage.Header{ID: uint16(i + 1)}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("reused.test."), Type: dnsmessage.TypeAAAA, Class: dnsmessage.ClassINET}}}
		raw, _ := query.Pack()
		conn.SetDeadline(time.Now().Add(time.Second))
		if _, err = conn.Write(raw); err != nil {
			t.Fatal("reused TUN DNS write", err)
		}
		buffer := make([]byte, maxDNSBytes)
		n, err := conn.Read(buffer)
		if err != nil || !validDNSReply(raw, buffer[:n]) {
			t.Fatal("reused TUN DNS socket lost response after local association expiry", err)
		}
	}
}
