package imap

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

func tlsFixture(t *testing.T) (TLSConfig, *atomic.Int32) {
	t.Helper()
	return tlsFixtureWith(t, nil)
}

func tlsFixtureWith(t *testing.T, wrap func(imapserver.Session) imapserver.Session) (TLSConfig, *atomic.Int32) {
	t.Helper()
	return tlsFixtureWithCaps(t, wrap, protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}})
}

func tlsFixtureWithCaps(t *testing.T, wrap func(imapserver.Session) imapserver.Session, caps protocol.CapSet, folders ...string) (TLSConfig, *atomic.Int32) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fixture.example.test"}, DNSNames: []string{"fixture.example.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("test-user", "test-password")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	if err := user.Create("fixture-retention", nil); err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if err := user.Create(folder, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(user)
	var sessions atomic.Int32
	srv := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		sessions.Add(1)
		session := imapserver.Session(mem.NewSession())
		if wrap != nil {
			session = wrap(session)
		}
		return session, nil, nil
	}, Caps: caps})
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := tls.NewListener(raw, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12})
	exited := make(chan error, 1)
	go func() { exited <- srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		select {
		case <-exited:
		case <-time.After(time.Second):
			t.Error("server shutdown timed out")
		}
	})
	return TLSConfig{Address: raw.Addr().String(), ServerName: "fixture.example.test", RootCAs: roots, Timeout: time.Second, MaxMessageBytes: 4096}, &sessions
}
func TestTLSVerifiedRoundTrip(t *testing.T) {
	cfg, _ := tlsFixture(t)
	ctx := context.Background()
	m, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	want := message(42)
	ref, err := m.Append(ctx, "INBOX", want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Read(ctx, ref)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("verified message mismatch: %v", err)
	}
}
func TestTLSRejectsWrongIdentityAndRoots(t *testing.T) {
	cfg, _ := tlsFixture(t)
	for _, name := range []string{"wrong-host", "unknown-root"} {
		t.Run(name, func(t *testing.T) {
			x := cfg
			if name == "wrong-host" {
				x.ServerName = "wrong.example.test"
			} else {
				x.RootCAs = x509.NewCertPool()
			}
			m, err := ConnectTLS(context.Background(), x, "test-user", "test-password")
			if m != nil {
				m.Close()
			}
			if err == nil || m != nil {
				t.Fatal("untrusted TLS accepted")
			}
		})
	}
}
func TestTLSRejectsInvalidCredentials(t *testing.T) {
	cfg, _ := tlsFixture(t)
	m, err := ConnectTLS(context.Background(), cfg, "test-user", "wrong-password")
	if m != nil {
		m.Close()
	}
	if err == nil || m != nil {
		t.Fatal("invalid credentials accepted")
	}
}
func TestTLSHandshakeBounded(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	peer := make(chan net.Conn, 1)
	go func() {
		c, e := ln.Accept()
		if e == nil {
			peer <- c
		} else {
			close(peer)
		}
	}()
	cfg := TLSConfig{Address: ln.Addr().String(), ServerName: "fixture.example.test", Timeout: 100 * time.Millisecond, MaxMessageBytes: 4096}
	start := time.Now()
	m, err := ConnectTLS(context.Background(), cfg, "test-user", "test-password")
	if m != nil {
		m.Close()
	}
	if err == nil || m != nil {
		t.Fatal("stalled peer accepted")
	}
	if time.Since(start) > time.Second {
		t.Fatal("handshake deadline exceeded")
	}
	if c := <-peer; c != nil {
		c.Close()
	}
}
