package netroute

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestSwitchDuringPlatformLookup(t *testing.T) {
	d := Dialer{Socket: net.Dialer{Timeout: time.Second}}
	d.Lookup = func(ctx context.Context, _ string) ([]netip.Addr, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := d.DialContext(ctx, "tcp4", "fixture.invalid:443")
	var dns *net.DNSError
	if !errors.As(err, &dns) || !dns.IsTemporary {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	d.Lookup = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.IPv6Loopback(), netip.MustParseAddr("::ffff:127.0.0.1"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	c, err := d.DialContext(t.Context(), "tcp4", "fixture.invalid:"+port)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}
