// Package relay carries TCP streams and UDP associations over one authenticated QUIC peer.
package relay

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"itom.local/mailstream"
	"math/big"
	mrand "math/rand/v2"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// A distinct ALPN prevents negotiation with earlier TCP relays.
const Protocol = "itom-exit-quic/1"

// Config contains no externally managed certificate paths.
type Config struct {
	Version        int    `json:"version,omitempty"`
	ExitPublic     string `json:"exit_public,omitempty"`
	ExitSeed       string `json:"exit_seed,omitempty"`
	Address        string `json:"address"`
	Listen         string `json:"listen,omitempty"`
	Key            string `json:"key"`
	TimeoutMS      int    `json:"connect_timeout_ms,omitempty"`
	DirectFallback *bool  `json:"direct_fallback,omitempty"`

	RetrySeconds   int `json:"retry_seconds,omitempty"`
	MaxConnections int `json:"max_connections,omitempty"`
}

// ErrTarget describes a destination failure, not an unavailable exit.
var ErrTarget = errors.New("exit could not connect to target") //nolint:gochecknoglobals // sentinel
// ai-generated: bounded settings validation before any listener starts.
func Load(path string) (Config, error) {
	var c Config
	f, e := os.Open(path)
	if e != nil {
		return c, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return c, e
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 || info.Mode().Perm() & ^os.FileMode(0640) != 0 {
		return c, errors.New("relay configuration must be a private regular file (0600 or 0640)")
	}
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil {
		return c, e
	}
	if len(b) > 65536 {
		return c, errors.New("relay configuration too large")
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, errors.New("invalid relay configuration JSON")
	}
	if _, e = keyBytes(c.Key); e != nil {
		return c, e
	}
	if e = validateIdentity(c); e != nil {
		return c, e
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 2500
	}
	if c.RetrySeconds == 0 {
		c.RetrySeconds = 15
	}
	if c.MaxConnections == 0 {
		c.MaxConnections = 2048
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 10000 || c.RetrySeconds < 1 || c.RetrySeconds > 300 || c.MaxConnections < 1 || c.MaxConnections > 65536 {
		return c, errors.New("invalid relay limits")
	}
	for _, a := range []string{c.Address, c.Listen} {
		if a != "" {
			if e = validTarget(a); e != nil {
				return c, e
			}
		}
	}
	return c, nil
}

// ai-generated: accept exactly one random 32-byte hexadecimal secret.
func keyBytes(raw string) ([]byte, error) {
	b, e := hex.DecodeString(raw)
	if e != nil || len(b) != 32 {
		return nil, errors.New("relay key must contain 64 hex characters")
	}
	return b, nil
}

// ai-generated: domain-separated identities authenticate both roles using the shared secret.
func identity(key []byte, role string) ed25519.PrivateKey {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte("ITOM encrypted exit v1\x00" + role))
	return ed25519.NewKeyFromSeed(h.Sum(nil))
}

// ai-generated: standard TLS 1.3 with mandatory role-specific public-key pinning.
func policy(c Config, server bool) (*tls.Config, error) {
	key, e := keyBytes(c.Key)
	if e != nil {
		return nil, e
	}
	role, peer := "client", "server"
	if server {
		role, peer = peer, role
	}
	private := identity(key, role)
	expected := identity(key, peer).Public().(ed25519.PublicKey)
	if e = validateIdentity(c); e != nil {
		return nil, e
	}
	if c.Version == 2 {
		if server {
			seed, err := keyBytes(c.ExitSeed)
			if err != nil {
				return nil, errors.New("missing private exit identity")
			}
			private = ed25519.NewKeyFromSeed(seed)
		} else {
			pinned, _ := keyBytes(c.ExitPublic)
			expected = ed25519.PublicKey(pinned)
		}
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return nil, e
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "itom-exit-v1-" + role}, NotBefore: time.Unix(0, 0), NotAfter: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, template, template, private.Public(), private)
	if e != nil {
		return nil, e
	}
	p := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}, NextProtos: []string{Protocol}, SessionTicketsDisabled: true}
	p.InsecureSkipVerify = true //nolint:gosec // mandatory VerifyConnection pins the PSK-derived identity, no public CA or hostname.
	p.VerifyConnection = func(cs tls.ConnectionState) error {
		if cs.NegotiatedProtocol != Protocol || len(cs.PeerCertificates) != 1 {
			return errors.New("relay authentication failed")
		}
		pub, ok := cs.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
		if !ok || subtle.ConstantTimeCompare(pub, expected) != 1 {
			return errors.New("relay key mismatch")
		}
		return nil
	}
	if server {
		p.ClientAuth = tls.RequireAnyClientCert
	}
	return p, nil
}

// Dialer shares the authenticated UDP connection, never a destination stream.
type Dialer struct {
	cfg                 Config
	tls                 *tls.Config
	mu                  sync.Mutex
	retry               time.Time
	probing             bool
	generation          uint64
	dialFailures        int
	exitUnavailable     atomic.Uint64
	streams, handshakes atomic.Uint64
	pool                peerPool
	packets             packetCounts
	Log                 func(string)
}

// ai-generated: prepare a reusable authenticated dialer.
func New(c Config) (*Dialer, error) {
	if e := validTarget(c.Address); e != nil {
		return nil, e
	}
	p, e := policy(c, false)
	if e != nil {
		return nil, e
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 2500
	}
	if c.RetrySeconds == 0 {
		c.RetrySeconds = 15
	}
	return &Dialer{cfg: c, tls: p}, nil
}

// Dial never falls back to ingress egress. A target denial leaves the
// connection usable. Only one caller can probe a recovering exit.
func (d *Dialer) Dial(ctx context.Context, target string, _ func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validTarget(target); err != nil {
		return nil, err
	}
	d.mu.Lock()
	retrying := !d.retry.IsZero()
	try := !retrying || (!d.probing && !time.Now().Before(d.retry))
	generation := d.generation
	if try && retrying {
		d.probing = true
	}
	d.mu.Unlock()
	if try {
		conn, err := d.Connect(ctx, target)
		available := err == nil || errors.Is(err, ErrTarget)
		canceled := ctx.Err() != nil
		d.mu.Lock()
		changed := d.generation == generation
		recovered, failed := false, false
		if changed {
			if retrying {
				d.probing = false
			}
			if available {
				d.dialFailures = 0
				recovered = retrying
				if recovered {
					d.generation++
					d.retry = time.Time{}
				}
			} else if !canceled {
				d.retry = time.Now().Add(d.retryDelay(err))
				d.generation++
				failed = true
			}
		}
		d.mu.Unlock()
		if recovered && d.Log != nil {
			d.Log("event=exit_recovered route=encrypted protocol=" + Protocol)
		}
		if failed {
			d.exitUnavailable.Add(1)
			if d.Log != nil {
				d.Log("event=exit_unavailable route=blocked protocol=" + Protocol)
			}
		}
		return conn, err
	}
	return nil, mailstream.ErrExitRelayCooldown
}

// retryDelay is called only under mu for a new outage generation. A paired
// exit is fail-closed: a single transient dial error should not deny every
// new OPEN for the entire configured cooldown. Probe only on demand, one
// at a time; repeated failures back off to the configured upper bound. TLS
// and setup errors retain the ordinary cooldown (including wrong identities).
func (d *Dialer) retryDelay(err error) time.Duration {
	ceiling := time.Duration(d.cfg.RetrySeconds) * time.Second
	if d.cfg.Version != 2 || !errors.Is(err, mailstream.ErrExitRelayDial) {
		d.dialFailures = 0
		return ceiling
	}
	d.dialFailures = min(d.dialFailures+1, 10)
	base := min(ceiling, time.Second<<(d.dialFailures-1))
	jitter := min(base/4, ceiling-base)
	if jitter > 0 {
		base += time.Duration(mrand.Int64N(int64(jitter) + 1))
	}
	return base
}

// ai-generated: reject invalid ports and oversized destination frames.
func validTarget(s string) error {
	h, p, e := net.SplitHostPort(s)
	if e != nil {
		return e
	}
	n, e := strconv.Atoi(p)
	if e != nil || n < 1 || n > 65535 || h == "" || len(h) > 253 {
		return errors.New("invalid relay endpoint")
	}
	return nil
}

// Metrics count bytes at the foreign destination socket, excluding TLS framing.
// They are transport counters, not remote-application delivery acknowledgements.
type Metrics struct {
	upload, download atomic.Uint64
	active           atomic.Int64
}
type Snapshot struct {
	UploadBytes, DownloadBytes uint64
	ActiveConnections          int64
}

func (m *Metrics) Snapshot() Snapshot {
	return Snapshot{m.upload.Load(), m.download.Load(), m.active.Load()}
}
func ServeMeasured(parent context.Context, c Config, ln net.PacketConn, m *Metrics) error {
	return serve(parent, c, ln, mailstream.PublicDial, m)
}

type targetDial func(context.Context, string, string) (net.Conn, error)
type measuredWriter struct {
	io.Writer
	counter *atomic.Uint64
}

func (w measuredWriter) Write(p []byte) (int, error) {
	n, e := w.Writer.Write(p)
	w.counter.Add(uint64(n))
	return n, e
}

type measuredReader struct {
	io.Reader
	counter *atomic.Uint64
}

func (r measuredReader) Read(p []byte) (int, error) {
	n, e := r.Reader.Read(p)
	r.counter.Add(uint64(n))
	return n, e
}

func (d *Dialer) NegotiationCounts() map[string]uint64 {
	return map[string]uint64{
		"quic_streams":                 d.streams.Load(),
		"quic_connections":             d.handshakes.Load(),
		"quic_datagrams_sent":          d.packets.sent.Load(),
		"quic_oversize_packets_sent":   d.packets.oversize.Load(),
		"quic_datagrams_discarded":     d.packets.discarded.Load(),
		"exit_unavailable_transitions": d.exitUnavailable.Load(),
	}
}

func (d *Dialer) RouteMode() string { return "encrypted_required" }
