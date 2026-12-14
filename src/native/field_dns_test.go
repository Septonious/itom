package mobile

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestDirectRaceRejectsFastInvalidAndPrefersMatchingPositive(t *testing.T) {
	for _, tc := range []string{"wrong-id", "wrong-owner", "wrong-question", "servfail", "refused", "format-error", "not-implemented", "negative", "empty", "short"} {
		t.Run(tc, func(t *testing.T) {
			var seen atomic.Uint32
			first := make(chan struct{})
			bad := udpResolver(t, func(q []byte) []byte {
				defer close(first)
				var a dnsmessage.Message
				if err := a.Unpack(dnsReply(t, q)); err != nil {
					t.Error(err)
					return nil
				}
				switch tc {
				case "wrong-id":
					a.ID++
				case "wrong-owner":
					a.Answers[0].Header.Name = dnsmessage.MustNewName("unrelated.test.")
				case "wrong-question":
					a.Questions[0].Name = dnsmessage.MustNewName("other.test.")
				case "servfail":
					a.RCode = dnsmessage.RCodeServerFailure
				case "refused":
					a.RCode = dnsmessage.RCodeRefused
				case "format-error":
					a.RCode = dnsmessage.RCodeFormatError
				case "not-implemented":
					a.RCode = dnsmessage.RCodeNotImplemented
				case "negative":
					a.RCode = dnsmessage.RCodeNameError
					a.Answers = nil
				case "empty":
					a.Answers = nil
				case "short":
					return []byte{1, 2}
				}
				b, _ := a.Pack()
				return b
			})
			good := udpResolver(t, func(q []byte) []byte {
				select {
				case <-first:
				case <-time.After(time.Second):
					return nil
				}
				time.Sleep(10 * time.Millisecond)
				return dnsReply(t, q)
			})
			r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, network, target string) (net.Conn, error) {
				var dest string
				switch network + " " + target {
				case "udp 31.131.251.83:53":
					seen.Or(1)
					dest = bad
				case "udp 77.88.8.8:53":
					seen.Or(2)
					dest = good
				default:
					t.Errorf("unexpected destination %q %q", network, target)
					return nil, net.ErrClosed
				}
				return (&net.Dialer{}).DialContext(ctx, network, dest)
			}, forbiddenTunnel(t))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := dnsQuestion("field.test")
			raw[0] = 42
			reply, err := r.exchange(t.Context(), raw)
			ips, _ := dnsAddresses(reply)
			if err != nil || len(ips) != 1 || ips[0].String() != "203.0.113.9" || reply[0] != 42 || seen.Load() != 3 {
				t.Fatal("no valid direct answer", err)
			}
			snap := (&Client{resolver: r}).trafficSnapshot()
			if snap.DNSBackupWins != 1 || snap.DNSPrimaryWins != 0 || snap.DNSIMAPFallback || snap.DNSFallbackAllowed || snap.DNSLookupFailures != 0 {
				t.Fatal("invalid DNS evidence", snap)
			}
		})
	}
}

func TestDirectOnlyNeverUsesOldFallbackState(t *testing.T) {
	r, err := newDNSResolver(defaultDNSSettings(), func(context.Context, string, string) (net.Conn, error) { return nil, net.ErrClosed }, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	r.fallbackActive.Store(1)
	q, _ := dnsQuestion("offline.test")
	if _, err = r.exchange(t.Context(), q); err == nil {
		t.Fatal("expected lookup failure")
	}
	snap := (&Client{resolver: r}).trafficSnapshot()
	if snap.DNSIMAPFallback || snap.DNSLookupFailures != 1 {
		t.Fatal(snap)
	}
}

func TestValidNegativePreservedWhenNeitherResolverHasAnAddress(t *testing.T) {
	addr := udpResolver(t, func(q []byte) []byte {
		var m dnsmessage.Message
		if m.Unpack(q) != nil {
			return nil
		}
		m.Response = true
		m.RCode = dnsmessage.RCodeNameError
		b, _ := m.Pack()
		return b
	})
	r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, n, s string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, addr)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := dnsQuestion("missing.test")
	b, err := r.exchange(t.Context(), q)
	if err != nil || replyKind(q, b) != negativeAnswer {
		t.Fatal("lost the negative response", err)
	}
}

func TestDNSFailureBreakdown(t *testing.T) {
	// Two rejected replies per failed lookup. Neither side should win or use mail.
	badReply := func(primary bool) string {
		return udpResolver(t, func(raw []byte) []byte {
			var a dnsmessage.Message
			if a.Unpack(dnsReply(t, raw)) != nil {
				t.Error("test reply")
				return nil
			}
			switch a.Questions[0].Type {
			case dnsmessage.TypeA:
				if primary {
					a.RCode = dnsmessage.RCodeServerFailure
				} else {
					a.RCode = dnsmessage.RCodeRefused
				}
			case dnsmessage.TypeAAAA:
				if primary {
					a.ID++
				} // Backup has an A record only.
			default:
				a.RCode = dnsmessage.RCodeFormatError
			}
			b, err := a.Pack()
			if err != nil {
				t.Error(err)
			}
			return b
		})
	}
	primary, backup := badReply(true), badReply(false)
	r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, network, target string) (net.Conn, error) {
		dst := backup
		if target == net.JoinHostPort(primaryDNS, "53") {
			dst = primary
		}
		return (&net.Dialer{}).DialContext(ctx, network, dst)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.endBearer()
	for _, typ := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA, dnsmessage.TypeTXT} {
		q := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("example.test."), Type: typ, Class: dnsmessage.ClassINET}}}
		raw, err := q.Pack()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.exchange(context.Background(), raw); err == nil {
			t.Fatalf("invalid reply accepted for %v", typ)
		}
	}
	s := (&Client{resolver: r}).trafficSnapshot()
	if s.DNSLookupFailures != 3 || s.DNSFailedA != 1 || s.DNSFailedAAAA != 1 || s.DNSFailedOther != 1 || s.DNSInvalidReplies != 6 || s.DNSBadEnvelope != 1 || s.DNSServFail != 1 || s.DNSRefused != 1 || s.DNSIncompleteAnswer != 1 || s.DNSOtherError != 2 || s.DNSFallbackAttempts != 0 || s.DNSPrimaryWins+s.DNSBackupWins != 0 {
		t.Fatalf("unexpected DNS accounting %+v", s)
	}
}
