package mobile

import (
	"context"
	"errors"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// Local positive override, in seconds. A handover still invalidates the cache.
const dnsPositiveSeconds = 1000

// An empty, unsigned EDNS(0) OPT can share a cache entry with requests
// advertising the same datagram size. Never replay client-specific options.
func plainOPT(opt dnsmessage.Resource) bool {
	body, ok := opt.Body.(*dnsmessage.OPTResource)
	return ok && opt.Header.Name.String() == "." && opt.Header.Class >= 512 &&
		opt.Header.TTL == 0 && len(body.Options) == 0
}

// Apply the same lifetime before either cache is populated, so the first
// caller, a concurrent waiter and a future application dial agree. Preserve
// explicit no-store, DNSSEC, opaque records and negative SOA semantics.
func positiveCacheTTL(q dnsmessage.Message, raw []byte) []byte {
	if q.CheckingDisabled || q.AuthenticData || len(q.Questions) != 1 ||
		q.Questions[0].Class != dnsmessage.ClassINET || len(q.Additionals) > 1 ||
		len(q.Additionals) == 1 && !plainOPT(q.Additionals[0]) {
		return raw
	}
	var m dnsmessage.Message
	if m.Unpack(raw) != nil || m.AuthenticData || m.RCode != dnsmessage.RCodeSuccess || m.Truncated || len(m.Answers) == 0 {
		return raw
	}
	for _, section := range [][]dnsmessage.Resource{m.Answers, m.Authorities, m.Additionals} {
		for _, rr := range section {
			if rr.Header.Type == dnsmessage.TypeOPT && plainOPT(rr) {
				continue
			}
			if _, opaque := rr.Body.(*dnsmessage.UnknownResource); opaque || rr.Header.TTL == 0 {
				return raw
			}
		}
	}
	for i := range m.Answers {
		m.Answers[i].Header.TTL = dnsPositiveSeconds
	}
	packed, err := m.Pack()
	if err != nil || len(packed) > maxDNSBytes {
		return raw
	}
	return packed
}

// Mail server names must resolve before an IMAP connection exists. Query
// both families through protected sockets, never through an application
// fallback or Android's system resolver. Identical concurrent logins share
// one race per family through the ordinary network-scoped pending map.
func (r *dnsResolver) mailLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return nil, errors.New("DNS_NAME")
	}
	bearer := r.currentBearer()
	family := func(typ dnsmessage.Type) []netip.Addr {
		msg := dnsmessage.Message{Header: dnsmessage.Header{RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: name, Type: typ, Class: dnsmessage.ClassINET}}}
		query, err := msg.Pack()
		if err != nil {
			return nil
		}
		reply, err := r.resolveMode(ctx, query, false)
		if err != nil {
			return nil
		}
		ips, _ := addressesForType(reply, typ)
		return ips
	}
	v6 := make(chan []netip.Addr, 1)
	go func() { v6 <- family(dnsmessage.TypeAAAA) }()
	addrs := append(family(dnsmessage.TypeA), (<-v6)...)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if bearer.Err() != nil {
		return nil, context.Canceled
	}
	if len(addrs) == 0 {
		return nil, errors.New("DNS_NO_ADDRESS")
	}
	return addrs, nil
}
