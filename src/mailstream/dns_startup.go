package mailstream

import (
	"bytes"
	"context"
	"encoding/json"
	"time"
)

// The authenticated initial grant carries server-owned DNS settings. The
// separator is unambiguous because account IDs cannot contain NUL.
func encodeDNSGrant(accounts []byte, config *DNSConfig) ([]byte, error) {
	if config == nil {
		return accounts, nil
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	if len(raw) > 8192 {
		return nil, ErrProtocol
	}
	return append(append(accounts, 0), raw...), nil
}
func decodeDNSGrant(data []byte) ([]byte, *DNSConfig, error) {
	accounts, raw, ok := bytes.Cut(data, []byte{0})
	if !ok {
		return accounts, nil, nil
	}
	if len(raw) > 8192 || len(raw) == 0 {
		return nil, nil, ErrProtocol
	}
	var cfg DNSConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, nil, ErrProtocol
	}
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	return accounts, &cfg, nil
}

// SetDNSStartup registers the client startup hook before the Noise handshake.
// A nil configuration is authoritative: the server has disabled DNS.
func (l *IMAPLink) SetDNSStartup(fn func(context.Context, *DNSConfig)) { l.dnsStartup = fn }

// WaitReady waits only for a usable feedback lane. Hybrid startup must use
// a short independent deadline and continue with mail when it expires.
func (c *DNSCarrier) WaitReady(ctx context.Context) error {
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		s := c.Status()
		if s.State == "failed" || s.State == "off" {
			return ErrClosed
		}
		if (s.State == "ready" || s.State == "degraded") && s.FeedbackLanesOpen > 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func (l *IMAPLink) releaseBootstrap() {
	if l.bootstrapRelease != nil {
		l.bootstrapOnce.Do(func() { close(l.bootstrapRelease) })
	}
}
