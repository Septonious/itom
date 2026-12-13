package tunnel

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"itom.local/core/datagram"
	"itom.local/core/routepolicy"
)

type markedExit struct {
	ExitRoute
	address, name string
}

func (m *markedExit) DialNamed(_ context.Context, address, name string, _ func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
	m.address, m.name = address, name
	return nil, nil
}
func TestExitHintsPreserveDestination(t *testing.T) {
	ip := "203.0.113.16"
	udp, _ := datagram.Host(netip.MustParseAddr(ip))
	for _, host := range []string{ip, udp} {
		h, e := routepolicy.NamedHost(host, "BÜCHER.Example.")
		if e != nil {
			t.Fatal(e)
		}
		m := new(markedExit)
		_, e = dialUserExit(t.Context(), "tcp", net.JoinHostPort(h, "443"), m)
		if e != nil || m.name != "xn--bcher-kva.example" || m.address != net.JoinHostPort(host, "443") {
			t.Fatal(e, m)
		}
	}
	for _, host := range []string{"example.org~name", "127.0.0.1~x~y", "127.0.0.1~", "192.0.2.1~1.1.1.1", "rtt.exit.itom.invalid~name"} {
		if _, _, e := routepolicy.SplitHost(host); e == nil {
			t.Fatal(host)
		}
	}
}
