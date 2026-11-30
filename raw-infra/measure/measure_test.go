package measure

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) (Config, func()) {
	t.Helper()
	return fixtureWith(t, nil)
}

func fixtureWith(t *testing.T, wrap func(*imapserver.Conn, imapserver.Session) imapserver.Session) (Config, func()) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	backend := imapmemserver.New()
	for _, a := range []string{"probe1", "probe2", "probe3", "probe4", "probe5"} {
		u := imapmemserver.NewUser(a, "test-password")
		if e := u.Create("INBOX", nil); e != nil {
			t.Fatal(e)
		}
		backend.AddUser(u)
	}
	srv := imapserver.New(&imapserver.Options{NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		session := backend.NewSession()
		if wrap != nil {
			session = wrap(conn, session)
		}
		return session, nil, nil
	}, Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}}, TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}}})
	ln, e := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if e != nil {
		t.Fatal(e)
	}
	go func() { _ = srv.Serve(ln) }()
	c := DefaultConfig()
	c.Mode = "bench"
	c.Address = ln.Addr().String()
	c.CAPem = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	c.Accounts = []Account{{"probe1", "test-password"}, {"probe2", "test-password"}}
	c.Sizes = []int{64, 1400}
	c.Parallel = []int{1, 2}
	c.Samples = 2
	c.Messages = 2
	c.TimeoutSec = 30
	c.PollMS = 5
	return c, func() { _ = srv.Close(); _ = ln.Close() }
}
func TestBudgetAndIdentity(t *testing.T) {
	c := DefaultConfig()
	c.Mode = "bench"
	c.Address = "localhost:993"
	c.Accounts = []Account{{"one", "secret"}}
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	c.MaxConnections = 2
	if c.Validate() == nil {
		t.Fatal("connection budget ignored")
	}
	c.MaxConnections = 32
	c.BudgetMB = 1
	if c.Validate() == nil {
		t.Fatal("payload budget ignored")
	}
	if string(message("a", 1, 64, "base64")) == string(message("a", 2, 64, "base64")) {
		t.Fatal("duplicate test body")
	}
}
func TestRealTLSBench(t *testing.T) {
	c, close := fixture(t)
	defer close()
	r := Run(context.Background(), c, nil)
	if r.Result != "ok" {
		t.Fatalf("report: %s", JSON(r))
	}
	if len(r.Groups) != 12 {
		t.Fatalf("expected 12 groups, got %d", len(r.Groups))
	}
	for _, g := range r.Groups {
		if g.Result != "ok" || g.WallMS <= 0 {
			t.Fatal(g)
		}
	}
	if strings.Contains(JSON(r), "test-password") || strings.Contains(JSON(r), "probe1") {
		t.Fatal("credentials leaked")
	}
	if len(r.Capabilities) != 2 {
		t.Fatal("missing capability results")
	}
}
func TestPairedEcho(t *testing.T) {
	c, close := fixture(t)
	defer close()
	c.Accounts = c.Accounts[:1]
	c.Token = NewToken()
	c.Mode = "peer"
	c.Parallel = []int{1}
	c.Samples = 2
	ready := make(chan struct{})
	done := make(chan Report, 1)
	go func() {
		done <- Run(context.Background(), c, func(s string) {
			if strings.HasPrefix(s, "READY") {
				closeReady(ready)
			}
		})
	}()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("peer did not start")
	}
	client := c
	client.Mode = "echo"
	r := Run(context.Background(), client, nil)
	if r.Result != "ok" {
		t.Fatalf("client: %s", JSON(r))
	}
	peer := <-done
	if peer.Result != "ok" {
		t.Fatalf("peer: %s", JSON(peer))
	}
	count := 0
	for _, s := range r.Samples {
		if s.Phase == "paired-echo-rtt" && s.Result == "ok" {
			count++
		}
	}
	if count != 4 {
		t.Fatal(count)
	}
}
func closeReady(ch chan struct{}) { close(ch) }
func TestCancelled(t *testing.T) {
	c, close := fixture(t)
	defer close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := Run(ctx, c, nil)
	if r.Result != "cancelled" {
		t.Fatal(r.Result)
	}
}
