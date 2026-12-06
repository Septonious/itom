package mailbox

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

type lostDelete struct {
	imapserver.Session
	conn     *imapserver.Conn
	commit   bool
	attempts *atomic.Int32
}

func (s lostDelete) Delete(name string) error {
	if name == "z-legacy" {
		s.attempts.Add(1)
		if s.commit {
			if e := s.Session.Delete(name); e != nil {
				return e
			}
		}
		s.conn.NetConn().Close()
		return nil
	}
	return s.Session.Delete(name)
}
func TestRC7PurgeContinuesAfterAmbiguousFolder(t *testing.T) {
	for _, commit := range []bool{false, true} {
		t.Run(map[bool]string{true: "committed", false: "not_committed"}[commit], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			if e != nil {
				t.Fatal(e)
			}
			cert := &x509.Certificate{SerialNumber: big.NewInt(1), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
			der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
			if e != nil {
				t.Fatal(e)
			}
			parsed, e := x509.ParseCertificate(der)
			if e != nil {
				t.Fatal(e)
			}
			roots := x509.NewCertPool()
			roots.AddCert(parsed)
			ln, e := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
			if e != nil {
				t.Fatal(e)
			}
			backend := imapmemserver.New()
			user := imapmemserver.NewUser("fixture", "fixture-password")
			backend.AddUser(user)
			for _, name := range []string{"INBOX", "z-legacy", "a-ordinary", "Trash"} {
				if e = user.Create(name, nil); e != nil {
					t.Fatal(e)
				}
			}
			var attempts atomic.Int32
			srv := imapserver.New(&imapserver.Options{Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}}, NewSession: func(c *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
				return lostDelete{backend.NewSession(), c, commit, &attempts}, nil, nil
			}})
			done := make(chan error, 1)
			go func() { done <- srv.Serve(ln) }()
			defer func() { srv.Close(); <-done }()
			cfg := Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLS: "tls", Username: "fixture", Password: "fixture-password"}
			dial := func(ctx context.Context) (*Client, error) {
				return dialMode(ctx, cfg, nil, &tls.Config{RootCAs: roots, ServerName: cfg.Host}, true)
			}
			c, e := dial(ctx)
			if e != nil {
				t.Fatal(e)
			}
			a := &Admin{client: c, redial: dial}
			defer a.Close()
			report, e := a.PurgeAll(ctx)
			if report.Verified != commit || (e == nil) != commit || attempts.Load() != 1 {
				t.Fatalf("report=%+v err=%v attempts=%d", report, e, attempts.Load())
			}
			present := map[string]bool{}
			for _, name := range report.Remaining {
				present[name] = true
			}
			if present["a-ordinary"] || !present["INBOX"] || !present["Trash"] || present["z-legacy"] == commit {
				t.Fatalf("incorrect inventory %+v", report)
			}
		})
	}
}
