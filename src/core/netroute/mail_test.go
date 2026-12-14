package netroute

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"
)

func TestMailDistributionCooldownRecovery(t *testing.T) {
	var p MailPool
	now := time.Unix(100, 0)
	ips := []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("192.0.2.3"), netip.MustParseAddr("192.0.2.4")}
	for turn := range 8 {
		v := slices.Clone(ips)
		if turn%2 == 1 {
			slices.Reverse(v)
		}
		p.order(v, uint64(turn), now)
		if v[0] != ips[turn%4] {
			t.Fatalf("concentration %d %v", turn, v)
		}
	}
	p.record(ips[1], now, true)
	p.record(ips[2], now, true)
	v := slices.Clone(ips)
	p.order(v, 1, now)
	if !slices.Equal(v, []netip.Addr{ips[3], ips[0], ips[1], ips[2]}) {
		t.Fatal("lost fallback", v)
	}
	p.record(ips[1], now, false)
	p.order(v, 1, now)
	if v[0] != ips[1] {
		t.Fatal("successful alternate still penalized")
	}
	p.order(v, 2, now.Add(30*time.Second))
	if v[0] != ips[2] {
		t.Fatal("cooldown stuck")
	}
	v = v[0:1]
	p.order(v, 0, now)
	if v[0] != ips[2] {
		t.Fatal("resurrected stale address")
	}
}

func TestMailDialFallbackHonorsPlatformAndPin(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	lookups := 0
	d := &Dialer{Lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
		lookups++
		return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("127.0.0.2")}, nil
	}}
	p := new(MailPool)
	dial := p.ForAccount(d, 1)
	for _, host := range []string{"fixture.invalid", "127.0.0.1"} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		c, e := dial.DialContext(ctx, "tcp4", net.JoinHostPort(host, port))
		cancel()
		if e != nil {
			t.Fatal(e)
		}
		c.Close()
	}
	if lookups != 1 || p.failed[0].addr.String() != "127.0.0.2" {
		t.Fatal(lookups, p.failed[0])
	}
}

func TestMailPeerDemotionRequiresIndependentEvidence(t *testing.T) {
	var p MailPool
	now := time.Now()
	slow, fast := "192.0.2.1:993", "192.0.2.2:993"
	reader := func(i int, peer string, ms int, at time.Time) {
		lane := mailLane{pool: &p, ordinal: i}
		lane.ObserveMailRead(peer, at, time.Duration(ms)*time.Millisecond)
	}
	check := func(at time.Time, want bool) {
		v := []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")}
		p.order(v, 0, at)
		if (v[0].String() == "192.0.2.2") != want {
			t.Fatal(at, want, v)
		}
	}
	for i := range 2 {
		at := now.Add(time.Duration(i) * time.Second)
		reader(0, slow, 130, at)
		reader(1, slow, 165, at)
		reader(2, fast, 6, at)
		reader(3, fast, 7, at)
		check(at, i == 1)
	}
	check(now.Add(5*time.Second), false)
	reader(4, slow, 7, now.Add(time.Second))
	check(now.Add(2*time.Second), false)
}
