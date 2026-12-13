// Package relay implements a PSK-authenticated TLS TCP exit without certificate files.
package relay

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"itom.local/core/datagram"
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

// The credit framing and identity are identical in both modes. Keep the
// original ALPN for bidirectional compatibility with ITOM 1.7.0. Only
// upgraded peers advertise support for datagram targets.
const datagramProtocol = Protocol + "+udp"

var ErrUDPUnsupported = errors.New("paired exit does not advertise UDP support")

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
	p := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}, NextProtos: []string{datagramProtocol, Protocol}, SessionTicketsDisabled: true}
	p.InsecureSkipVerify = true //nolint:gosec // mandatory VerifyConnection pins the PSK-derived identity, no public CA or hostname.
	p.VerifyConnection = func(cs tls.ConnectionState) error {
		if (cs.NegotiatedProtocol != Protocol && cs.NegotiatedProtocol != datagramProtocol) || len(cs.PeerCertificates) != 1 {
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

// Dialer shares only TLS settings and cooldown state, never destination TCP streams.
type Dialer struct {
	cfg                                                    Config
	tls                                                    *tls.Config
	mu                                                     sync.Mutex
	retry                                                  time.Time
	probing                                                bool
	generation                                             uint64
	dialFailures                                           int
	fallbackAttempts, fallbackEstablished, exitUnavailable atomic.Uint64
	creditConnections                                      atomic.Uint64
	udpAdvertised                                          atomic.Bool
	Log                                                    func(string)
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

// Dial uses ingress-side direct egress only for explicitly opted-in unpaired exits when
// the encrypted exit is unavailable. Only setup failures qualify: a confirmed destination
// denial is not an exit outage, and no application bytes have been sent yet.
// A single recovery attempt after cooldown prevents a reconnect storm.
func (d *Dialer) Dial(ctx context.Context, target string, direct func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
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
				route := "blocked"
				if d.allowDirectFallback() {
					route = "direct"
				}
				d.Log("event=exit_unavailable route=" + route + " protocol=" + Protocol)
			}
		}
		if err == nil {
			return conn, nil
		}
		if available || canceled || !d.allowDirectFallback() {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !d.allowDirectFallback() {
		return nil, mailstream.ErrExitRelayCooldown
	}
	d.fallbackAttempts.Add(1)
	conn, err := direct(ctx, target)
	if err == nil && conn != nil {
		d.fallbackEstablished.Add(1)
	}
	return conn, err
}

// A configured paired exit is always required. Legacy unpaired configurations
// retain the historical explicit opt-in only; absent/false never bypasses TLS.
func (d *Dialer) allowDirectFallback() bool {
	return d.cfg.Version == 0 && d.cfg.DirectFallback != nil && *d.cfg.DirectFallback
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

// AdvertisesUDP reports the last authenticated connection's capability.
// Routing checks the individual connection, even across a live exit update.
func (d *Dialer) AdvertisesUDP() bool { return d.udpAdvertised.Load() }

// Connect authenticates one TLS connection and awaits a bounded target response.
func (d *Dialer) Connect(ctx context.Context, target string) (net.Conn, error) {
	if e := validTarget(target); e != nil {
		return nil, e
	}
	setup, cancel := context.WithTimeout(ctx, time.Duration(d.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	raw, e := (&net.Dialer{KeepAlive: 30 * time.Second}).DialContext(setup, "tcp", d.cfg.Address)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelayDial, e)
	}
	// Both supported ALPN values require credit framing.
	conn := tls.Client(raw, d.tls)
	stop := context.AfterFunc(setup, func() { _ = raw.Close() })
	defer stop()
	ok := false
	defer func() {
		if !ok {
			_ = conn.Close()
		}
	}()
	deadline, _ := setup.Deadline()
	_ = conn.SetDeadline(deadline)
	if e = conn.HandshakeContext(setup); e != nil {
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelayTLS, e)
	}
	udp := conn.ConnectionState().NegotiatedProtocol == datagramProtocol
	d.udpAdvertised.Store(udp)
	if !udp && datagram.IsTarget(target) {
		// Treat this as a target restriction. A healthy TCP exit must
		// remain available, and no marker is sent to its DNS resolver.
		return nil, fmt.Errorf("%w: %w: %w", ErrTarget, mailstream.ErrExitPolicy, ErrUDPUnsupported)
	}
	frame := make([]byte, 3+len(target))
	frame[0] = exitConnect
	binary.BigEndian.PutUint16(frame[1:], uint16(len(target)))
	copy(frame[3:], target)
	if _, e = io.Copy(conn, bytes.NewReader(frame)); e != nil {
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelaySetup, e)
	}
	var ack [1]byte
	if _, e = io.ReadFull(conn, ack[:]); e != nil {
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelaySetup, e)
	}
	if ack[0] != 0 {
		reason := mailstream.ErrExitConnect
		// Fixed authenticated target result; unknown codes remain generic.
		switch mailstream.OpenFailureReason(ack[0] ^ 0x80) {
		case mailstream.OpenFailurePolicy:
			reason = mailstream.ErrExitPolicy
		case mailstream.OpenFailureDNS:
			reason = mailstream.ErrExitDNS
		case mailstream.OpenFailureTimeout:
			reason = context.DeadlineExceeded
		case mailstream.OpenFailureCanceled:
			reason = context.Canceled
		}
		return nil, fmt.Errorf("%w: %w", ErrTarget, reason)
	}
	if !stop() || setup.Err() != nil {
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelaySetup, setup.Err())
	}
	_ = conn.SetDeadline(time.Time{})
	ok = true
	d.creditConnections.Add(1)
	return newCreditConn(conn), nil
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

// ai-generated: limit simultaneous handshakes and close all streams on process cancellation.
func Serve(parent context.Context, c Config, ln net.Listener) error {
	return ServeMeasured(parent, c, ln, nil)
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
func ServeMeasured(parent context.Context, c Config, ln net.Listener, m *Metrics) error {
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

// ServeWithDial allows a controlled in-process fixture to restrict destinations
// to its generated local origins. The production exit command always calls
// Serve, which enforces PublicDial and cannot configure a private target bypass.
func ServeWithDial(parent context.Context, c Config, ln net.Listener, dial targetDial) error {
	return serve(parent, c, ln, dial, nil)
}
func serve(parent context.Context, c Config, ln net.Listener, dial targetDial, m *Metrics) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer ln.Close()
	p, e := policy(c, true)
	if e != nil {
		return e
	}
	go func() { <-ctx.Done(); _ = ln.Close() }()
	limit := c.MaxConnections
	if limit == 0 {
		limit = 2048
	}
	slots := make(chan struct{}, limit)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	for {
		raw, e := ln.Accept()
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = raw.Close()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); defer func() { <-slots }(); serveConn(ctx, tls.Server(raw, p), dial, m) }()
	}
}

// ai-generated: authenticate before target selection, preserving half-closes and bounded shutdown.
func serveConn(ctx context.Context, c *tls.Conn, dial targetDial, m *Metrics) {
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if c.HandshakeContext(ctx) != nil {
		return
	}
	var op [1]byte
	if _, e := io.ReadFull(c, op[:]); e != nil || op[0] != exitConnect {
		return
	}
	var h [2]byte
	if _, e := io.ReadFull(c, h[:]); e != nil {
		return
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n < 1 || n > 1024 {
		return
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(c, b); e != nil {
		return
	}
	if validTarget(string(b)) != nil {
		return
	}
	setup, cancel := context.WithTimeout(ctx, 5*time.Second)
	var out net.Conn
	var e error
	if string(b)==RTTTarget {
		// TLS peer is already authenticated. Terminate here, not at an
		// external server; use the same credit framing as application DATA.
		out=OpenRTTEcho(ctx,RTTExit)
	} else {
		out, e = datagram.Open(setup, string(b), dial)
	}
	setupErr := setup.Err()
	cancel()
	if e == nil && (out == nil || setupErr != nil) {
		e = mailstream.ErrExitConnect
	}
	if e != nil {
		if out != nil {
			_ = out.Close()
		}
		_, _ = c.Write([]byte{0x80 | byte(mailstream.ClassifyOpenFailure(e, false, setupErr))})
		return
	}
	defer out.Close()
	// All credit-negotiated streams need bounded origin-side
	// read-ahead. Cap the socket before acknowledging the destination so
	// a fast origin cannot accumulate a multi-megabyte receive queue.
	if tcp, ok := out.(*net.TCPConn); ok {
		_ = tcp.SetReadBuffer(128 << 10)
	}
	var upload io.Writer = out
	var download io.Reader = out
	if m != nil {
		m.active.Add(1)
		defer m.active.Add(-1)
		upload = measuredWriter{out, &m.upload}
		download = measuredReader{out, &m.download}
	}
	stopOut := context.AfterFunc(ctx, func() { _ = out.Close() })
	defer stopOut()
	if _, e = c.Write([]byte{0}); e != nil {
		return
	}
	_ = c.SetDeadline(time.Time{})
	link := newCreditConn(c)
	defer link.Close()
	done := make(chan struct{})
	go func() {
		_, e := io.Copy(upload, link)
		if e != nil || string(b)==RTTTarget {
			_ = out.Close()
		} else if half, ok := out.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
		close(done)
	}()
	_, _ = io.Copy(link, download)
	finErr := link.CloseWrite()
	_ = link.SetReadDeadline(time.Now().Add(30 * time.Second))
	<-done
	if finErr == nil && c.ConnectionState().NegotiatedProtocol == Protocol {
		link.drainLegacyWindows()
	}
}

// Negotiated connection counts are diagnostic only, not a scheduling signal.
func (d *Dialer) NegotiationCounts() map[string]uint64 {
	return map[string]uint64{"credit": d.creditConnections.Load(), "legacy": 0, "direct_fallback_attempts": d.fallbackAttempts.Load(), "direct_fallback_established": d.fallbackEstablished.Load(), "exit_unavailable_transitions": d.exitUnavailable.Load()}
}

// RouteMode reports policy rather than live reachability.
func (d *Dialer) RouteMode() string {
	if d.allowDirectFallback() {
		return "encrypted_optional"
	}
	return "encrypted_required"
}
