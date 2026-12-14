package mobile

import (
	"container/list"
	"context"
	"errors"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const dnsCacheSize = 1024

var errDNSUncachedLayout = errors.New("DNS_UNCACHED_RECORD_LAYOUT")

type dnsQueryKey struct {
	name       string
	typ        dnsmessage.Type
	rd, cd, ad bool
	directOnly bool
	udpSize    dnsmessage.Class
}

type dnsQueryPending struct {
	done          chan struct{}
	reply         []byte
	err           error
	canceled      bool
	stored, until time.Time
}

type dnsReplyEntry struct {
	key           dnsQueryKey
	raw           []byte
	stored, until time.Time
}

// Session-local, bounded LRU, owned by dnsResolver.mu. Persistent fake-IP
// mappings are separate: they never authorize reuse of expired DNS answers.
type dnsReplyCache struct {
	entries map[dnsQueryKey]*list.Element
	lru     list.List
}

func cacheQuestion(raw []byte) (dnsmessage.Message, dnsQueryKey, bool) {
	var q dnsmessage.Message
	if len(raw) > maxDNSBytes || q.Unpack(raw) != nil || q.Response || q.OpCode != 0 || len(q.Questions) != 1 || len(q.Answers) != 0 || len(q.Authorities) != 0 || len(q.Additionals) > 1 {
		return q, dnsQueryKey{}, false
	}
	a := q.Questions[0]
	switch a.Type {
	case dnsmessage.TypeA, dnsmessage.TypeAAAA, dnsmessage.TypeNS, dnsmessage.TypeCNAME, dnsmessage.TypeSOA, dnsmessage.TypePTR, dnsmessage.TypeMX, dnsmessage.TypeTXT, dnsmessage.TypeSRV:
	default:
		return q, dnsQueryKey{}, false
	}
	key := dnsQueryKey{name: strings.ToLower(a.Name.String()), typ: a.Type, rd: q.RecursionDesired, cd: q.CheckingDisabled, ad: q.AuthenticData}
	if len(q.Additionals) == 1 {
		opt := q.Additionals[0]
		if !plainOPT(opt) {
			return q, dnsQueryKey{}, false
		}
		key.udpSize = opt.Header.Class
	}
	return q, key, a.Class == dnsmessage.ClassINET
}

func replyForQuestion(raw []byte, q dnsmessage.Message, age time.Duration) ([]byte, error) {
	var answer dnsmessage.Message
	if err := answer.Unpack(raw); err != nil {
		return nil, err
	}
	for _, section := range [][]dnsmessage.Resource{answer.Answers, answer.Authorities, answer.Additionals} {
		for _, resource := range section {
			if _, opaque := resource.Body.(*dnsmessage.UnknownResource); opaque {
				// Opaque RDATA may contain offsets into the original message.
				// Repacking its known neighbours can invalidate those offsets.
				return nil, errDNSUncachedLayout
			}
		}
	}
	answer.ID = q.ID
	answer.Questions = q.Questions
	if answer.RCode == dnsmessage.RCodeNameError || len(answer.Answers) == 0 {
		for i := range answer.Authorities {
			a := &answer.Authorities[i]
			if body, ok := a.Body.(*dnsmessage.SOAResource); ok {
				a.Header.TTL = min(a.Header.TTL, body.MinTTL)
			}
		}
	}
	// Round remaining TTL down, never extend a record by a fractional second.
	seconds := uint32(max(0, (age+time.Second-1)/time.Second))
	for _, section := range [][]dnsmessage.Resource{answer.Answers, answer.Authorities, answer.Additionals} {
		for i := range section {
			if section[i].Header.Type != dnsmessage.TypeOPT {
				section[i].Header.TTL -= min(section[i].Header.TTL, seconds)
			}
		}
	}
	packed, err := answer.Pack()
	if err == nil && len(packed) > maxDNSBytes {
		return nil, errors.New("DNS_SIZE")
	}
	return packed, err
}

func (c *dnsReplyCache) get(key dnsQueryKey, q dnsmessage.Message, now time.Time) ([]byte, bool) {
	e := c.entries[key]
	if e == nil {
		return nil, false
	}
	entry := e.Value.(dnsReplyEntry)
	if !now.Before(entry.until) {
		delete(c.entries, key)
		c.lru.Remove(e)
		return nil, false
	}
	raw, err := replyForQuestion(entry.raw, q, now.Sub(entry.stored))
	if err != nil {
		return nil, false
	}
	c.lru.MoveToFront(e)
	return raw, true
}

func (c *dnsReplyCache) put(key dnsQueryKey, raw []byte, now time.Time) {
	var answer dnsmessage.Message
	if answer.Unpack(raw) != nil || answer.Truncated || (answer.RCode != dnsmessage.RCodeSuccess && answer.RCode != dnsmessage.RCodeNameError) {
		return
	}
	ttl := uint32(dnsPositiveSeconds)
	negative := answer.RCode == dnsmessage.RCodeNameError || len(answer.Answers) == 0
	if negative {
		soa := false
		for i := range answer.Authorities {
			a := &answer.Authorities[i]
			if body, ok := a.Body.(*dnsmessage.SOAResource); ok && a.Header.Class == dnsmessage.ClassINET {
				a.Header.TTL = min(a.Header.TTL, body.MinTTL)
				ttl = min(ttl, a.Header.TTL)
				soa = true
			}
		}
		// RFC 2308: no invented negative TTL, and no caching of transient
		// timeout/SERVFAIL/REFUSED responses or unauthoritative empty replies.
		if !soa {
			return
		}
	}
	for _, section := range [][]dnsmessage.Resource{answer.Answers, answer.Authorities, answer.Additionals} {
		for _, a := range section {
			if a.Header.Type == dnsmessage.TypeOPT {
				if key.udpSize == 0 || !plainOPT(a) {
					return
				}
				continue
			}
			if _, opaque := a.Body.(*dnsmessage.UnknownResource); opaque {
				return
			}
			ttl = min(ttl, a.Header.TTL)
		}
	}
	if ttl == 0 {
		return
	}
	packed, err := answer.Pack()
	if err != nil || len(packed) > maxDNSBytes {
		return
	}
	if c.entries == nil {
		c.entries = make(map[dnsQueryKey]*list.Element)
	}
	entry := dnsReplyEntry{key, packed, now, now.Add(time.Duration(ttl) * time.Second)}
	if e := c.entries[key]; e != nil {
		e.Value = entry
		c.lru.MoveToFront(e)
		return
	}
	if len(c.entries) >= dnsCacheSize {
		e := c.lru.Back()
		delete(c.entries, e.Value.(dnsReplyEntry).key)
		c.lru.Remove(e)
	}
	c.entries[key] = c.lru.PushFront(entry)
}

// Share one upstream race for simultaneous equivalent questions. A canceled
// owner releases its sockets; other live callers retry together rather than
// inheriting that caller's cancellation. No extra background worker is created.
func (r *dnsResolver) resolve(ctx context.Context, raw []byte) ([]byte, error) {
	return r.resolveMode(ctx, raw, r.settings.ITOMFallback)
}

func (r *dnsResolver) resolveMode(ctx context.Context, raw []byte, allowMail bool) ([]byte, error) {
	deadline := time.Now().Add(5 * time.Second)
	q, key, cacheable := cacheQuestion(raw)
	// Keep startup independent from an optional application fallback owner.
	key.directOnly = !allowMail && r.settings.ITOMFallback
	if !cacheable {
		return r.exchangeOn(ctx, raw, r.currentBearer(), allowMail)
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r.mu.Lock()
		if reply, ok := r.answers.get(key, q, time.Now()); ok {
			r.cacheHits.Add(1)
			r.mu.Unlock()
			return reply, nil
		}
		// Share one deadline across all retries, without allocating a timer on cache hits.
		if until, ok := ctx.Deadline(); !ok || until.After(deadline) {
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, deadline)
			defer cancel()
		}
		bearer := r.bearer
		if pending := r.queries[key]; pending != nil {
			r.sharedQueries.Add(1)
			r.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-bearer.Done():
				continue
			case <-pending.done:
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if pending.canceled || bearer.Err() != nil {
					continue
				}
				if pending.err != nil {
					return nil, pending.err
				}
				if !pending.until.IsZero() && !time.Now().Before(pending.until) {
					continue
				}
				reply, err := replyForQuestion(pending.reply, q, time.Since(pending.stored))
				if err != nil {
					// Preserve the original exchange if any record layout or
					// packet-size limit prevents safe rebinding to this caller.
					return r.exchangeOn(ctx, raw, r.currentBearer(), allowMail)
				}
				return reply, err
			}
		}
		pending := &dnsQueryPending{done: make(chan struct{})}
		if r.queries == nil {
			r.queries = make(map[dnsQueryKey]*dnsQueryPending)
		}
		r.queries[key] = pending
		r.cacheMisses.Add(1)
		r.mu.Unlock()
		reply, err := r.exchangeOn(ctx, raw, bearer, allowMail)
		r.mu.Lock()
		// An owner from a lost bearer must never overwrite or delete the
		// newer owner's entry, including when both questions are identical.
		if bearer.Err() != nil {
			pending.canceled = true
			close(pending.done)
			r.mu.Unlock()
			continue
		}
		pending.reply, pending.err, pending.canceled = reply, err, ctx.Err() != nil
		pending.stored = time.Now()
		if err == nil && !pending.canceled {
			r.answers.put(key, reply, pending.stored)
			if e := r.answers.entries[key]; e != nil {
				pending.until = e.Value.(dnsReplyEntry).until
			}
		}
		delete(r.queries, key)
		close(pending.done)
		r.mu.Unlock()
		if pending.canceled || bearer.Err() != nil {
			return nil, ctx.Err()
		}
		return reply, err
	}
}
