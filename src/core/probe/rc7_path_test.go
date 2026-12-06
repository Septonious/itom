package probe

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
)

type delayedNoop struct {
	imapserver.Session
	delay time.Duration
}

func (s delayedNoop) Poll(w *imapserver.UpdateWriter, allow bool) error {
	time.Sleep(s.delay)
	return s.Session.Poll(w, allow)
}

func TestRC7ProbePinsActualPeerAndPreservesTLSIdentity(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"imap.fixture.invalid"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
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
	// Same provider name/port, different physical peers. A certificate with
	// only the hostname SAN proves pinning never substitutes the IP for SNI.
	tc := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tc)
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln2, err := tls.Listen("tcp", net.JoinHostPort("127.0.0.2", strings.Split(ln.Addr().String(), ":")[1]), tc)
	if err != nil {
		ln.Close()
		t.Fatal(err)
	}
	for i, l := range []net.Listener{ln, ln2} {
		backend := imapmemserver.New()
		backend.AddUser(imapmemserver.NewUser("private-user", "private-password"))
		delay := time.Duration(i) * 43 * time.Millisecond
		srv := imapserver.New(&imapserver.Options{Caps: imap.CapSet{imap.CapIMAP4rev1: {}}, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return delayedNoop{backend.NewSession(), delay}, nil, nil
		}})
		done := make(chan error, 1)
		go func() { done <- srv.Serve(l) }()
		t.Cleanup(func() { srv.Close(); <-done })
	}
	c, err := servercfg.New("fixture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.AddUser("fixture"); err != nil {
		t.Fatal(err)
	}
	id, err := c.AddAccount(mailbox.Config{Host: "imap.fixture.invalid", Port: port, TLS: "tls", Username: "private-user", Password: "private-password"})
	if err != nil {
		t.Fatal(err)
	}
	dial := func(ctx context.Context, cfg mailbox.Config, folders []string) (*mailbox.Client, error) {
		return mailbox.DialWithRoots(ctx, cfg, folders, roots)
	}
	var previous uint64
	for _, ip := range []string{"127.0.0.1", "127.0.0.2"} {
		var out bytes.Buffer
		if err := checkIMAP(context.Background(), c, id, &out, dial, ip, 3, 250*time.Millisecond); err != nil {
			t.Fatalf("%s: %v", out.String(), err)
		}
		if strings.Contains(out.String(), "private-") {
			t.Fatal("credential in probe output")
		}
		var count int
		var conn uint64
		for _, line := range strings.Split(out.String(), "\n") {
			if !strings.HasPrefix(line, "imap_path ") {
				continue
			}
			var p mailbox.PathProbe
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "imap_path ")), &p); err != nil {
				t.Fatal(err)
			}
			count++
			peer, _, err := net.SplitHostPort(p.Connection.Peer)
			if err != nil || peer != ip || p.Connection.DialMode != "pinned" || !p.OK || p.Connection.ID == 0 || p.LastWireWriteNS < p.StartedNS || p.LastWireReadNS < p.StartedNS {
				t.Fatalf("bad path sample: %+v", p)
			}
			read, write := false, false
			for _, w := range p.Wire {
				if w.EndNS < p.StartedNS || w.Bytes <= 0 {
					t.Fatal("invalid wire timestamp/count")
				}
				read = read || w.Direction == "read"
				write = write || w.Direction == "write"
			}
			if !read || !write || p.WireDropped != 0 {
				t.Fatalf("missing bounded TLS wire trace: %+v", p.Wire)
			}
			if count == 1 {
				conn = p.Connection.ID
				if conn == previous {
					t.Fatal("reused socket ID")
				}
			} else if conn != p.Connection.ID {
				t.Fatal("samples moved to a different connection")
			}
			if ip == "127.0.0.2" && p.DurationUS < 40000 {
				t.Fatalf("slow endpoint not observed: %d", p.DurationUS)
			}
			t.Logf("peer=%s sample=%d noop_us=%d tcp_before=%+v tcp_after=%+v", peer, count, p.DurationUS, p.Before, p.After)
		}
		if count != 3 {
			t.Fatal("missing samples")
		}
		previous = conn
	}
	bad := c
	bad.Accounts = append([]servercfg.Account(nil), c.Accounts...)
	bad.Accounts[0].Mail.Host = "wrong.fixture.invalid"
	var failure bytes.Buffer
	if err := checkIMAP(context.Background(), bad, id, &failure, dial, "127.0.0.1", 1, 0); err == nil || !strings.Contains(failure.String(), `"peer":"127.0.0.1:`) || !strings.Contains(failure.String(), `"stage":"tls"`) || strings.Contains(failure.String(), "private-") {
		t.Fatalf("TLS failure did not preserve safe path attribution: %s %v", failure.String(), err)
	}
	if c.Accounts[0].Mail.DialIP != "" {
		t.Fatal("persisted override")
	}
}
