package mobile

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func aliasQuestion(t *testing.T) []byte {
	t.Helper()
	q := dnsmessage.Message{Header: dnsmessage.Header{RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("app.example."), Type: dnsmessage.TypeAAAA, Class: dnsmessage.ClassINET}}}
	b, err := q.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func aliasNegative(q []byte) dnsmessage.Message {
	var m dnsmessage.Message
	if m.Unpack(q) != nil {
		panic("invalid fixture")
	}
	m.Response = true
	name := m.Questions[0].Name
	for _, target := range []string{"alias.example.", "ipv4.CDN.test."} {
		next := dnsmessage.MustNewName(target)
		m.Answers = append(m.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET, TTL: 8}, Body: &dnsmessage.CNAMEResource{CNAME: next}})
		name = next
	}
	m.Authorities = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("cdn.test."), Class: dnsmessage.ClassINET, TTL: 60}, Body: &dnsmessage.SOAResource{NS: dnsmessage.MustNewName("ns.cdn.test."), MBox: dnsmessage.MustNewName("hostmaster.cdn.test."), MinTTL: 5}}}
	return m
}

func TestDNSAliasNegativeProof(t *testing.T) {
	q := aliasQuestion(t)
	for _, tc := range []string{"valid", "no-soa", "original-zone", "partial-suffix", "wrong-class", "loop", "wrong-owner", "truncated", "wrong-family", "fork"} {
		t.Run(tc, func(t *testing.T) {
			m := aliasNegative(q)
			switch tc {
			case "no-soa":
				m.Authorities = nil
			case "original-zone":
				m.Authorities[0].Header.Name = dnsmessage.MustNewName("example.")
			case "partial-suffix":
				m.Authorities[0].Header.Name = dnsmessage.MustNewName("dn.test.")
			case "wrong-class":
				m.Authorities[0].Header.Class = 3
			case "loop":
				m.Answers[1].Body = &dnsmessage.CNAMEResource{CNAME: m.Questions[0].Name}
			case "wrong-owner":
				m.Answers[0].Header.Name = dnsmessage.MustNewName("other.test.")
			case "truncated":
				m.Truncated = true
			case "wrong-family":
				m.Answers = append(m.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("ipv4.cdn.test."), Class: dnsmessage.ClassINET, TTL: 10}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}})
			case "fork":
				m.Answers[1].Header.Name = m.Questions[0].Name
			}
			raw, err := m.Pack()
			if err != nil {
				t.Fatal(err)
			}
			want := rejected
			if tc == "valid" {
				want = negativeAnswer
			}
			if got := replyKind(q, raw); got != want {
				t.Fatalf("got %d want %d", got, want)
			}
		})
	}
}

func TestDNSAliasNegativeRaceAndCache(t *testing.T) {
	for _, positive := range []bool{false, true} {
		var dials atomic.Int32
		ready := make(chan struct{}, 2)
		first := udpResolver(t, func(q []byte) []byte {
			m := aliasNegative(q)
			b, _ := m.Pack()
			select {
			case ready <- struct{}{}:
			default:
			}
			return b
		})
		other := udpResolver(t, func(q []byte) []byte {
			m := aliasNegative(q)
			if positive {
				select {
				case <-ready:
				case <-time.After(time.Second):
					return nil
				}
				time.Sleep(10 * time.Millisecond)
				m.Authorities = nil
				m.Answers = append(m.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("ipv4.cdn.test."), Class: dnsmessage.ClassINET, TTL: 10}, Body: &dnsmessage.AAAAResource{AAAA: [16]byte{0x20, 1, 0x0d, 0xb8, 15: 1}}})
			}
			b, _ := m.Pack()
			return b
		})
		r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, n, s string) (net.Conn, error) {
			dials.Add(1)
			addr := first
			if s == net.JoinHostPort(backupDNS, "53") {
				addr = other
			}
			return (&net.Dialer{}).DialContext(ctx, n, addr)
		}, forbiddenTunnel(t))
		if err != nil {
			t.Fatal(err)
		}
		defer r.endBearer()
		raw := aliasQuestion(t)
		for i := range 2 {
			raw[1] = byte(i + 1)
			answer, err := r.resolve(t.Context(), raw)
			if err != nil || !validDNSReply(raw, answer) {
				t.Fatal(err)
			}
			var m dnsmessage.Message
			if m.Unpack(answer) != nil {
				t.Fatal("decode")
			}
			if positive {
				if replyKind(raw, answer) != positiveAnswer || len(m.Answers) != 3 || i == 0 && m.Answers[0].Header.TTL != dnsPositiveSeconds {
					t.Fatal("positive lost race or TTL")
				}
			} else if replyKind(raw, answer) != negativeAnswer || m.Answers[0].Header.TTL > 8 || i == 1 && m.Authorities[0].Header.TTL > 5 {
				t.Fatal("negative TTL extended")
			}
		}
		s := (&Client{resolver: r}).trafficSnapshot()
		if dials.Load() != 2 || s.DNSCacheHits != 1 || s.DNSInvalidReplies+s.DNSLookupFailures+s.DNSFallbackAttempts+s.DNSNameErrors != 0 || s.DNSPrimaryWins+s.DNSBackupWins != 1 {
			t.Fatal(s)
		}
		if positive && (s.DNSBackupWins != 1 || s.DNSNoData != 0) || !positive && (s.DNSNoData != 1 || s.DNSAliasNoData != 1) {
			t.Fatal(s)
		}
		q, key, _ := cacheQuestion(raw)
		if !positive {
			entry := r.answers.entries[key].Value.(dnsReplyEntry)
			if _, ok := r.answers.get(key, q, entry.stored.Add(5*time.Second)); ok {
				t.Fatal("negative outlived SOA minimum")
			}
		}
	}
}
