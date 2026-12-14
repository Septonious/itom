package mobile

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const primaryDNS = "31.131.251.83"
const backupDNS = "77.88.8.8"
const maxDNSBytes = 4096
const directDNSTimeout = 250 * time.Millisecond

type dnsSettings struct {
	Primary      string `json:"primary"`
	Backup       string `json:"backup"`
	ITOMFallback bool   `json:"itom_fallback"`
}

func defaultDNSSettings() dnsSettings {
	return dnsSettings{Primary: primaryDNS, Backup: backupDNS}
}
func (s dnsSettings) validate() error {
	for i, value := range []string{s.Primary, s.Backup} {
		if value == "" && i == 1 {
			continue
		}
		ip, err := netip.ParseAddr(value)
		if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() || ip.Unmap() == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			return errors.New("DNS_ADDRESS")
		}
	}
	primary, _ := netip.ParseAddr(s.Primary)
	backup, _ := netip.ParseAddr(s.Backup)
	if backup.IsValid() && primary.Unmap() == backup.Unmap() {
		return errors.New("DNS_DUPLICATE")
	}
	if s.ITOMFallback && s.Backup == "" {
		return errors.New("DNS_BACKUP_REQUIRED")
	}
	return nil
}

type dnsDial func(context.Context, string, string) (net.Conn, error)
type dnsCacheEntry struct {
	ips   []netip.Addr
	until time.Time
}
type dnsResolver struct {
	bearer                                      context.Context
	endBearer                                   context.CancelFunc
	settings                                    dnsSettings
	direct                                      dnsDial // must protect and bind every UDP/TCP socket before connect
	tunnel                                      dnsDial // used ONLY when explicitly configured
	mu                                          sync.Mutex
	cache                                       map[string]dnsCacheEntry
	answers                                     dnsReplyCache
	queries                                     map[dnsQueryKey]*dnsQueryPending
	cacheHits, cacheMisses, sharedQueries       atomic.Uint64
	primaryWins, backupWins                     atomic.Uint64
	noData, aliasNoData, nameErrors             atomic.Uint64
	rejections                                  [dnsRejectionCount]atomic.Uint64
	failedA, failedAAAA, failedOther            atomic.Uint64
	directTimeouts, directErrors, directRetries atomic.Uint64
	fallbackActive                              atomic.Int32
	fallbackAttempts                            atomic.Uint64
}

func newDNSResolver(s dnsSettings, direct, tunnel dnsDial) (*dnsResolver, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if direct == nil || s.ITOMFallback && tunnel == nil {
		return nil, errors.New("DNS_DIALER")
	}
	bearer, cancel := context.WithCancel(context.Background())
	return &dnsResolver{bearer: bearer, endBearer: cancel, settings: s, direct: direct, tunnel: tunnel, cache: make(map[string]dnsCacheEntry)}, nil
}

// Invalidate both TTL caches and detach all pending owners before the new
// network can use this resolver. Lifetime counters and fake-IP identity survive.
func (r *dnsResolver) changeNetwork() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.endBearer()
	r.bearer, r.endBearer = context.WithCancel(context.Background())
	r.cache = make(map[string]dnsCacheEntry)
	r.answers = dnsReplyCache{}
	r.queries = nil
}

func (r *dnsResolver) currentBearer() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bearer
}

func dnsQuestion(host string) ([]byte, error) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return nil, errors.New("DNS_NAME")
	}
	return (&dnsmessage.Message{Header: dnsmessage.Header{RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}}).Pack()
}

func validDNSReply(query, reply []byte) bool {
	var msg dnsmessage.Message
	return unpackMatchingReply(query, reply, &msg)
}

func unpackMatchingReply(query, reply []byte, a *dnsmessage.Message) bool {
	var q dnsmessage.Message
	if len(reply) > maxDNSBytes || q.Unpack(query) != nil || a.Unpack(reply) != nil || !a.Response || a.ID != q.ID || a.OpCode != q.OpCode || len(a.Questions) != 1 || len(q.Questions) != 1 {
		return false
	}
	return strings.EqualFold(a.Questions[0].Name.String(), q.Questions[0].Name.String()) && a.Questions[0].Type == q.Questions[0].Type && a.Questions[0].Class == q.Questions[0].Class
}

type dnsAnswerKind uint8

const (
	rejected dnsAnswerKind = iota
	negativeAnswer
	positiveAnswer
)

// A rejected direct reply is distinct from a failed lookup. The other
// resolver can still win, and a single lookup can reject two replies.
type dnsRejection uint8

const (
	dnsAccepted dnsRejection = iota
	dnsBadEnvelope
	dnsServFail
	dnsRefused
	dnsOtherError
	dnsIncompleteAnswer
	dnsRejectionCount
)

func replyKind(query, reply []byte) dnsAnswerKind {
	kind, _ := classifyDNSReply(query, reply)
	return kind
}

// A negative response can be legitimate. Prefer a matching positive answer
// within the same direct deadline. Never let a transient error win a race.
func classifyDNSReply(query, reply []byte) (dnsAnswerKind, dnsRejection) {
	var msg dnsmessage.Message
	if !unpackMatchingReply(query, reply, &msg) || msg.Truncated {
		return rejected, dnsBadEnvelope
	}
	for _, extra := range msg.Additionals {
		if extra.Header.Type == dnsmessage.TypeOPT && extra.Header.TTL>>24 != 0 {
			return rejected, dnsOtherError
		}
	}
	switch msg.RCode {
	case dnsmessage.RCodeNameError:
		return negativeAnswer, dnsAccepted
	case dnsmessage.RCodeServerFailure:
		return rejected, dnsServFail
	case dnsmessage.RCodeRefused:
		return rejected, dnsRefused
	case dnsmessage.RCodeSuccess:
	default:
		return rejected, dnsOtherError
	}
	kind := dnsAnswer(&msg)
	if kind == rejected {
		return rejected, dnsIncompleteAnswer
	}
	return kind, dnsAccepted
}

// Distinguish a missing RRset from a broken alias chain. A recursive
// resolver can return CNAMEs and no AAAA for an IPv4-only destination.
// RFC 2308 negative evidence belongs to the final name, which can live
// in a different zone. Never promote an unrelated answer or a referral.
func dnsAnswer(msg *dnsmessage.Message) dnsAnswerKind {
	if len(msg.Questions) != 1 {
		return rejected
	}
	if msg.RCode == dnsmessage.RCodeNameError {
		return negativeAnswer
	}
	if msg.RCode != dnsmessage.RCodeSuccess {
		return rejected
	}
	q := msg.Questions[0]
	name := q.Name.String()
	for hops := 0; hops < 16; hops++ {
		next := ""
		for _, answer := range msg.Answers {
			if answer.Header.Class != q.Class || !strings.EqualFold(answer.Header.Name.String(), name) {
				continue
			}
			if answer.Header.Type == q.Type || q.Type == dnsmessage.TypeALL {
				return positiveAnswer
			}
			if cname, ok := answer.Body.(*dnsmessage.CNAMEResource); ok {
				if next != "" {
					return rejected
				}
				next = cname.CNAME.String()
			}
		}
		if next != "" {
			name = next
			continue
		}
		// With no matching terminal RR, every answer must be a link in
		// this chain. A loop never reaches this point.
		if hops != len(msg.Answers) {
			return rejected
		}
		for _, rr := range msg.Authorities {
			if rr.Header.Class != q.Class || rr.Header.Type != dnsmessage.TypeSOA {
				continue
			}
			zone := rr.Header.Name.String()
			if zone == "." || strings.EqualFold(name, zone) || len(name) > len(zone) &&
				name[len(name)-len(zone)-1] == '.' && strings.EqualFold(name[len(name)-len(zone):], zone) {
				return negativeAnswer
			}
		}
		// Preserve plain empty, non-cacheable responses without authority.
		if hops == 0 && len(msg.Authorities) == 0 {
			return negativeAnswer
		}
		return rejected
	}
	return rejected
}

func usableDNSReply(query, reply []byte) bool {
	return replyKind(query, reply) != rejected
}

func (r *dnsResolver) exchange(ctx context.Context, raw []byte) ([]byte, error) {
	return r.exchangeOn(ctx, raw, r.currentBearer(), r.settings.ITOMFallback)
}

func (r *dnsResolver) exchangeOn(ctx context.Context, raw []byte, bearer context.Context, allowMail bool) ([]byte, error) {
	if bearer.Err() != nil {
		return nil, context.Canceled
	}
	var query dnsmessage.Message
	if len(raw) > maxDNSBytes || query.Unpack(raw) != nil || query.Response || query.OpCode != 0 || len(query.Questions) != 1 {
		return nil, errors.New("DNS_QUERY")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(bearer, cancel)
	defer stop()
	packet := append([]byte(nil), raw...)
	if _, err := rand.Read(packet[:2]); err != nil {
		return nil, err
	}
	// Every cache miss begins directly. A failing query never switches the
	// next question to mail, including across simultaneous lookups.
	reply, err := r.directRace(ctx, packet, allowMail)
	if err != nil && allowMail && r.settings.ITOMFallback && ctx.Err() == nil && bearer.Err() == nil {
		r.fallbackAttempts.Add(1)
		r.fallbackActive.Add(1)
		reply, err = r.imapQuery(ctx, packet)
		r.fallbackActive.Add(-1)
	}
	if bearer.Err() != nil {
		return nil, context.Canceled
	}
	var result dnsmessage.Message
	if err != nil || !unpackMatchingReply(packet, reply, &result) {
		if ctx.Err() == nil {
			switch query.Questions[0].Type {
			case dnsmessage.TypeA:
				r.failedA.Add(1)
			case dnsmessage.TypeAAAA:
				r.failedAAAA.Add(1)
			default:
				r.failedOther.Add(1)
			}
		}
		return nil, errors.New("DNS_RESOLVER_FAILED")
	}
	copy(reply[:2], raw[:2])
	if result.RCode == dnsmessage.RCodeNameError {
		r.nameErrors.Add(1)
	} else if dnsAnswer(&result) == negativeAnswer {
		r.noData.Add(1)
		if len(result.Answers) > 0 {
			r.aliasNoData.Add(1)
		}
	} else {
		reply = positiveCacheTTL(query, reply)
	}
	if !query.CheckingDisabled {
		r.rememberOn(reply, bearer)
	}
	return reply, nil
}

func (r *dnsResolver) directRace(ctx context.Context, raw []byte, allowMail bool) ([]byte, error) {
	// Keep the existing 125 ms primary retry and 250 ms opt-in fallback.
	// Direct-only lookups can still use a late response on the same sockets.
	budget := directDNSTimeout
	if !allowMail {
		budget = 650 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	type result struct {
		primary bool
		body    []byte
		err     error
	}
	results := make(chan result, 2)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	count := 0
	for _, host := range []string{r.settings.Primary, r.settings.Backup} {
		if host == "" {
			continue
		}
		count++
		workers.Go(func() {
			address := net.JoinHostPort(host, "53")
			var retry *atomic.Uint64
			if host == r.settings.Primary {
				retry = &r.directRetries
			}
			body, err := socketQuery(ctx, r.direct, "udp", address, raw, retry)
			if err == nil && len(body) >= 12 && binary.BigEndian.Uint16(body) == binary.BigEndian.Uint16(raw) && body[2]&2 != 0 {
				body, err = dnsSocketExchange(ctx, r.direct, "tcp", address, raw)
			}
			results <- result{host == r.settings.Primary, body, err}
		})
	}
	accept := func(v result) ([]byte, error) {
		if v.primary {
			r.primaryWins.Add(1)
		} else {
			r.backupWins.Add(1)
		}
		return v.body, nil
	}
	var negative result
	timedOut := false
	for range count {
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded && negative.body != nil {
				return accept(negative)
			}
			if ctx.Err() == context.DeadlineExceeded {
				r.directTimeouts.Add(1)
			}
			return nil, ctx.Err()
		case v := <-results:
			if v.err != nil {
				var timeout net.Error
				if errors.As(v.err, &timeout) && timeout.Timeout() {
					timedOut = true
				}
				continue
			}
			kind, reason := classifyDNSReply(raw, v.body)
			switch kind {
			case positiveAnswer:
				return accept(v)
			case negativeAnswer:
				if negative.body == nil {
					negative = v
				}
			default:
				r.rejections[reason].Add(1)
			}
		}
	}
	if negative.body != nil {
		return accept(negative)
	}
	if ctx.Err() == context.DeadlineExceeded || timedOut {
		r.directTimeouts.Add(1)
	} else if ctx.Err() == nil {
		r.directErrors.Add(1)
	}
	return nil, errors.New("DNS_RESOLVER_FAILED")
}

func (r *dnsResolver) imapQuery(ctx context.Context, raw []byte) ([]byte, error) {
	if !r.settings.ITOMFallback || r.tunnel == nil {
		return nil, errors.New("DNS_FALLBACK_DISABLED")
	}
	for _, host := range []string{r.settings.Primary, r.settings.Backup} {
		if host == "" {
			continue
		}
		call, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		address := net.JoinHostPort(host, "53")
		reply, err := dnsSocketExchange(call, r.tunnel, "tcp", address, raw)
		cancel()
		if err == nil && usableDNSReply(raw, reply) {
			return reply, nil
		}
	}
	return nil, errors.New("DNS_RESOLVER_FAILED")
}

func dnsSocketExchange(ctx context.Context, dial dnsDial, network, address string, raw []byte) ([]byte, error) {
	return socketQuery(ctx, dial, network, address, raw, nil)
}

func minTimeForRetry(end time.Time) time.Time {
	return time.Now().Add(min(directDNSTimeout/2, time.Until(end)/2))
}

func socketQuery(ctx context.Context, dial dnsDial, network, address string, raw []byte, retry *atomic.Uint64) ([]byte, error) {
	conn, err := dial(ctx, network, address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if network == "udp" {
		if _, err = conn.Write(raw); err != nil {
			return nil, err
		}
		body := make([]byte, maxDNSBytes+1)
		// Allow one early repeat on the primary socket. Keep the same
		// protected socket, query ID and absolute deadline.
		end, ok := ctx.Deadline()
		half := minTimeForRetry(end)
		if retry != nil && ok && time.Now().Before(half) && conn.SetReadDeadline(half) == nil {
			n, err := conn.Read(body)
			var timeout net.Error
			if n != 0 || !errors.As(err, &timeout) || !timeout.Timeout() || ctx.Err() != nil || !time.Now().Before(end) {
				return body[:n], err
			}
			if err = conn.SetReadDeadline(end); err != nil {
				return nil, err
			}
			if _, err = conn.Write(raw); err != nil {
				return nil, err
			}
			retry.Add(1)
		}
		n, err := conn.Read(body)
		return body[:n], err
	}
	packet := binary.BigEndian.AppendUint16(nil, uint16(len(raw)))
	packet = append(packet, raw...)
	if _, err = io.Copy(conn, bytes.NewReader(packet)); err != nil {
		return nil, err
	}
	var header [2]byte
	if _, err = io.ReadFull(conn, header[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(header[:]))
	if n < 12 || n > maxDNSBytes {
		return nil, errors.New("DNS_SIZE")
	}
	reply := make([]byte, n)
	_, err = io.ReadFull(conn, reply)
	return reply, err
}

func dnsAddresses(raw []byte) ([]netip.Addr, time.Duration) {
	return addressesForType(raw, dnsmessage.TypeA)
}

func addressesForType(raw []byte, typ dnsmessage.Type) ([]netip.Addr, time.Duration) {
	var m dnsmessage.Message
	if m.Unpack(raw) != nil || len(m.Questions) != 1 || m.RCode != dnsmessage.RCodeSuccess || m.Truncated || m.Questions[0].Type != typ || m.Questions[0].Class != dnsmessage.ClassINET {
		return nil, 0
	}
	name := strings.ToLower(m.Questions[0].Name.String())
	ttl := uint32(3600)
	for range 16 {
		changed := false
		for _, a := range m.Answers {
			if c, ok := a.Body.(*dnsmessage.CNAMEResource); ok && a.Header.Class == dnsmessage.ClassINET && strings.ToLower(a.Header.Name.String()) == name {
				name, ttl, changed = strings.ToLower(c.CNAME.String()), min(ttl, a.Header.TTL), true
				break
			}
		}
		if !changed {
			var ips []netip.Addr
			for _, a := range m.Answers {
				if a.Header.Type != typ || a.Header.Class != dnsmessage.ClassINET || strings.ToLower(a.Header.Name.String()) != name || len(ips) >= 16 {
					continue
				}
				switch address := a.Body.(type) {
				case *dnsmessage.AResource:
					ips = append(ips, netip.AddrFrom4(address.A))
				case *dnsmessage.AAAAResource:
					ips = append(ips, netip.AddrFrom16(address.AAAA))
				default:
					continue
				}
				ttl = min(ttl, a.Header.TTL)
			}
			return ips, time.Duration(ttl) * time.Second
		}
	}
	return nil, 0
}
func (r *dnsResolver) remember(raw []byte) {
	r.rememberOn(raw, r.currentBearer())
}

func (r *dnsResolver) rememberOn(raw []byte, bearer context.Context) {
	ips, ttl := dnsAddresses(raw)
	if len(ips) == 0 || ttl == 0 {
		return
	}
	var m dnsmessage.Message
	m.Unpack(raw)
	// CD can intentionally obtain records rejected by a validating resolver.
	// Those replies must not seed ordinary application address lookups.
	if m.CheckingDisabled {
		return
	}
	name := strings.ToLower(strings.TrimSuffix(m.Questions[0].Name.String(), "."))
	r.mu.Lock()
	defer r.mu.Unlock()
	if bearer.Err() != nil {
		return
	}
	if len(r.cache) >= dnsCacheSize {
		if _, exists := r.cache[name]; !exists {
			// Evict one expiring record, never the whole working set.
			var oldest string
			var expiry time.Time
			for key, entry := range r.cache {
				if expiry.IsZero() || entry.until.Before(expiry) {
					oldest, expiry = key, entry.until
				}
			}
			delete(r.cache, oldest)
		}
	}
	r.cache[name] = dnsCacheEntry{ips: ips, until: time.Now().Add(ttl)}
}

// Successful A records are immutable while cached. Both application dials and
// fake-DNS answers share the same bounded TTL; expired answers are never reused.
func (r *dnsResolver) cached(name string) (dnsCacheEntry, bool) {
	r.mu.Lock()
	entry, ok := r.cache[name]
	r.mu.Unlock()
	valid := ok && time.Now().Before(entry.until)
	if valid {
		r.cacheHits.Add(1)
	}
	return entry, valid
}

func (r *dnsResolver) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	name := strings.ToLower(strings.TrimSuffix(host, "."))
	cached, ok := r.cached(name)
	if ok {
		return append([]netip.Addr(nil), cached.ips...), nil
	}
	query, err := dnsQuestion(name)
	if err != nil {
		return nil, err
	}
	reply, err := r.resolve(ctx, query)
	if err != nil {
		return nil, err
	}
	ips, _ := dnsAddresses(reply)
	if len(ips) == 0 {
		return nil, errors.New("DNS_NO_IPV4")
	}
	return ips, nil
}
