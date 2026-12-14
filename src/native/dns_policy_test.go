package mobile

import (
	"context"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestDNSPositiveLifetimeAndNetworkChange(t *testing.T) {
	var calls atomic.Int32
	upstream := udpResolver(t, func(q []byte) []byte { return dnsReply(t, q) })
	r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, n, addr string) (net.Conn, error) {
		calls.Add(1)
		return (&net.Dialer{}).DialContext(ctx, n, upstream)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDNS(filepath.Join(t.TempDir(), "fake.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := &Client{ctx: t.Context(), host: pressureDNSHost{}, dns: db, resolver: r}
	raw, _ := dnsQuestion("cache.test")
	q, key, _ := cacheQuestion(raw)
	first, err := c.answer(raw)
	var msg dnsmessage.Message
	if err != nil || msg.Unpack(first) != nil || len(msg.Answers) != 1 || msg.Answers[0].Header.TTL != 1000 {
		t.Fatal("first TUN answer", err, msg.Answers)
	}
	e := r.answers.entries[key].Value.(dnsReplyEntry)
	if e.until.Sub(e.stored) != 1000*time.Second || time.Until(r.cache["cache.test"].until) < 999*time.Second {
		t.Fatal("cache lifetimes disagree")
	}
	q.ID = 70
	last, ok := r.answers.get(key, q, e.stored.Add(999*time.Second))
	if !ok || msg.Unpack(last) != nil || msg.ID != 70 || msg.Answers[0].Header.TTL != 1 {
		t.Fatal("cache did not age reply")
	}
	if _, ok = r.answers.get(key, q, e.until); ok {
		t.Fatal("cache lived beyond 1,000 seconds")
	}
	if _, err = c.answer(raw); err != nil || calls.Load() != 2 {
		t.Fatal("unexpected repeat upstream lookup")
	}
	r.changeNetwork()
	if _, err = c.answer(raw); err != nil || calls.Load() != 4 {
		t.Fatal("network switch reused cached answer")
	}
}

func TestDNSMailBootstrapUsesPairCachesBothFamiliesAndNeverFallsBack(t *testing.T) {
	var primary, backup atomic.Int32
	upstream := udpResolver(t, func(q []byte) []byte {
		var m dnsmessage.Message
		if err := m.Unpack(q); err != nil {
			return nil
		}
		typ := m.Questions[0].Type
		if typ == dnsmessage.TypeA {
			return dnsReply(t, q)
		}
		m.Response = true
		m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: m.Questions[0].Name, Type: typ, Class: dnsmessage.ClassINET, TTL: 1200}, Body: &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::1").As16()}}}
		b, _ := m.Pack()
		return b
	})
	s := defaultDNSSettings()
	s.ITOMFallback = true
	r, err := newDNSResolver(s, func(ctx context.Context, n, addr string) (net.Conn, error) {
		switch addr {
		case "31.131.251.83:53":
			primary.Add(1)
		case "77.88.8.8:53":
			backup.Add(1)
		default:
			t.Errorf("unexpected resolver %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, n, upstream)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		ips, err := r.mailLookup(t.Context(), "mail.test")
		if err != nil || !slices.Equal(ips, []netip.Addr{netip.MustParseAddr("203.0.113.9"), netip.MustParseAddr("2001:db8::1")}) {
			t.Fatal(ips, err)
		}
	}
	if primary.Load() != 2 || backup.Load() != 2 {
		t.Fatal("did not share cached results", primary.Load(), backup.Load())
	}
	r.direct = func(context.Context, string, string) (net.Conn, error) { return nil, net.ErrClosed }
	r.changeNetwork()
	if _, err = r.mailLookup(t.Context(), "mail.test"); err == nil || r.fallbackAttempts.Load() != 0 {
		t.Fatal("bootstrap used mail")
	}
}

func TestDNSDirectOnlyAcceptsLateReplyWithoutChangingResolvers(t *testing.T) {
	var calls atomic.Int32
	slow := udpResolver(t, func(raw []byte) []byte {
		time.Sleep(315 * time.Millisecond)
		return dnsReply(t, raw)
	})
	r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, n, addr string) (net.Conn, error) {
		calls.Add(1)
		return (&net.Dialer{}).DialContext(ctx, n, slow)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := dnsQuestion("late.test")
	if _, err = r.resolve(t.Context(), raw); err != nil || calls.Load() != 2 || r.directRetries.Load() != 1 || r.fallbackAttempts.Load() != 0 {
		t.Fatal("late resolver reply failed", err)
	}
}
