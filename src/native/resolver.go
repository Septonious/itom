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
const backupDNS = "185.22.234.229"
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
	bearer                                            context.Context
	endBearer                                         context.CancelFunc
	settings                                          dnsSettings
	direct                                            dnsDial // must protect and bind every UDP/TCP socket before connect
	tunnel                                            dnsDial // used ONLY when explicitly configured
	mu                                                sync.Mutex
	cache                                             map[string]dnsCacheEntry
	answers                                           dnsReplyCache
	queries                                           map[dnsQueryKey]*dnsQueryPending
	cacheHits, cacheMisses, sharedQueries             atomic.Uint64
	primaryWins, backupWins, invalidReplies, failures atomic.Uint64
	directTimeouts, directErrors, directRetries       atomic.Uint64
	imap                                              atomic.Bool // scoped to one native/VPN session; never reset on line reconnect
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
// network can use this resolver. Keep lifetime counters and the optional
// session-scoped fallback latch. Fake-IP identity is owned separately.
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
	var q, a dnsmessage.Message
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

// A negative response can be legitimate. Prefer a matching positive answer
// within the same direct deadline. Never let a transient error win a race.
func replyKind(query, reply []byte) dnsAnswerKind {
	if !validDNSReply(query, reply) {
		return rejected
	}
	var msg dnsmessage.Message
	if msg.Unpack(reply) != nil || msg.Truncated {
		return rejected
	}
	for _, extra := range msg.Additionals {
		if extra.Header.Type == dnsmessage.TypeOPT && extra.Header.TTL>>24 != 0 {
			return rejected
		}
	}
	if msg.RCode == dnsmessage.RCodeNameError {
		return negativeAnswer
	}
	if msg.RCode != dnsmessage.RCodeSuccess {
		return rejected
	}
	if len(msg.Answers) == 0 {
		return negativeAnswer
	}
	q := msg.Questions[0]
	name := q.Name.String()
	for range 16 {
		next := ""
		for _, answer := range msg.Answers {
			if answer.Header.Class != q.Class || !strings.EqualFold(answer.Header.Name.String(), name) {
				continue
			}
			if answer.Header.Type == q.Type || q.Type == dnsmessage.TypeALL {
				return positiveAnswer
			}
			if cname, ok := answer.Body.(*dnsmessage.CNAMEResource); ok {
				next = cname.CNAME.String()
			}
		}
		if next == "" {
			return rejected
		}
		name = next
	}
	return rejected
}

func usableDNSReply(query, reply []byte) bool {
	return replyKind(query, reply) != rejected
}

func (r *dnsResolver) exchange(ctx context.Context, raw []byte) ([]byte, error) {
	return r.exchangeOn(ctx, raw, r.currentBearer())
}

func (r *dnsResolver) exchangeOn(ctx context.Context, raw []byte, bearer context.Context) ([]byte, error) {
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
	var reply []byte
	var err error
	if r.settings.ITOMFallback && r.imap.Load() {
		reply, err = r.imapQuery(ctx, packet)
	} else {
		reply, err = r.directRace(ctx, packet)
		if err != nil && r.settings.ITOMFallback && ctx.Err() == nil {
			r.mu.Lock()
			if bearer.Err() != nil || ctx.Err() != nil {
				r.mu.Unlock()
				return nil, context.Canceled
			}
			r.imap.Store(true)
			r.mu.Unlock()
			reply, err = r.imapQuery(ctx, packet)
		}
	}
	if bearer.Err() != nil {
		return nil, context.Canceled
	}
	if err != nil || !validDNSReply(packet, reply) {
		if ctx.Err() == nil {
			r.failures.Add(1)
		}
		return nil, errors.New("DNS_RESOLVER_FAILED")
	}
	copy(reply[:2], raw[:2])
	if !query.CheckingDisabled {
		r.rememberOn(reply, bearer)
	}
	return reply, nil
}

func (r *dnsResolver) directRace(ctx context.Context, raw []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, directDNSTimeout)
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
			switch replyKind(raw, v.body) {
			case positiveAnswer:
				return accept(v)
			case negativeAnswer:
				if negative.body == nil {
					negative = v
				}
			default:
				r.invalidReplies.Add(1)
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
		// If neither resolver has won by halfway through the direct
		// budget, allow one repeat on the primary socket. Keep the same
		// protected socket, query ID and absolute 250 ms deadline.
		end, ok := ctx.Deadline()
		half := end.Add(-directDNSTimeout / 2)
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
	var m dnsmessage.Message
	if m.Unpack(raw) != nil || len(m.Questions) != 1 || m.RCode != dnsmessage.RCodeSuccess || m.Truncated || m.Questions[0].Type != dnsmessage.TypeA || m.Questions[0].Class != dnsmessage.ClassINET {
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
				if address, ok := a.Body.(*dnsmessage.AResource); ok && a.Header.Class == dnsmessage.ClassINET && strings.ToLower(a.Header.Name.String()) == name && len(ips) < 16 {
					ips = append(ips, netip.AddrFrom4(address.A))
					ttl = min(ttl, a.Header.TTL)
				}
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
