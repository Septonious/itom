package field

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"itom.local/engine/carrier/imap"
)

func config(t *testing.T) Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return Config{"field-test-user", "field-test-password", dir, true}
}

// Withhold tagged completion after a real commit. The reader can see bytes
// that the sender must leave charged. No replay or inferred success.
type lostTag struct{ imapserver.Session }

func (s lostTag) Append(folder string, r protocol.LiteralReader, o *protocol.AppendOptions) (*protocol.AppendData, error) {
	data, err := s.Session.Append(folder, r, o)
	if folder == upFolder && err == nil && data.UID == 2 {
		return nil, errors.New("test-only lost acknowledgement")
	}
	return data, err
}

func local(t *testing.T, cfg Config, lose bool) imap.TLSConfig {
	t.Helper()
	cert := httptest.NewTLSServer(nil)
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	cert.Close()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser(cfg.User, cfg.Password)
	for _, name := range []string{"INBOX", upFolder, downFolder} {
		if err := user.Create(name, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		Caps: protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}, protocol.CapIdle: {}},
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			s := imapserver.Session(mem.NewSession())
			if lose {
				s = lostTag{s}
			}
			return s, nil, nil
		},
	})
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: cert.TLS.Certificates, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	t.Cleanup(func() {
		srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("server did not stop")
		}
	})
	host, _, _ := net.SplitHostPort(ln.Addr().String())
	return imap.TLSConfig{Address: ln.Addr().String(), ServerName: host, RootCAs: roots, Timeout: 3 * time.Second, MaxMessageBytes: maxLiteral}
}

func TestFieldPair(t *testing.T) {
	for _, test := range []string{"complete", "wrong-code", "lost-tag", "cancel", "missing-ledger"} {
		t.Run(test, func(t *testing.T) {
			if testing.Short() && test == "complete" {
				t.Skip("full TLS exchange in non-short suite")
			}
			phone, peer := config(t), config(t)
			server := local(t, peer, test == "lost-tag")
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			ready := make(chan string, 1)
			done := make(chan Report, 1)
			go func() { done <- run(ctx, peer, server, "", func(code string) error { ready <- code; return nil }) }()
			var code string
			select {
			case code = <-ready:
			case early := <-done:
				t.Fatal(early.Text())
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if test == "wrong-code" {
				code = strings.Repeat("0", 32)
			}
			if test == "missing-ledger" {
				phone.Provision = false
			}
			if test == "cancel" {
				cancel()
			}
			r := run(ctx, phone, server, code, nil)
			if test != "complete" {
				cancel()
			}
			var other Report
			select {
			case other = <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("peer leaked")
			}
			for _, out := range []Report{r, other} {
				for _, secret := range []string{code, phone.Password, phone.User, phone.Directory, peer.Directory} {
					if strings.Contains(out.Text(), secret) {
						t.Fatal("secret in report")
					}
				}
			}
			switch test {
			case "complete":
				if r.Trial == "" || r.Trial != other.Trial || r.NoReceipt != 1 || other.NoReceipt != 0 || r.Direction == other.Direction {
					t.Fatal(r.Text(), other.Text())
				}
				for _, out := range []Report{r, other} {
					t.Log(out.Text())
					if out.Status != "complete" || len(out.Samples) != rounds || out.Unconfirmed != 0 || out.Consumed != 5*(64+1400+16384+maxPayload) || out.Retained != uint64(out.Sent) {
						t.Fatal("incomplete exchange")
					}
					for _, s := range out.Samples {
						if s.RTT < s.Append || s.Append <= 0 || s.Literal <= s.Payload {
							t.Fatal(s)
						}
					}
				}
				// No subsequent trial can write into a populated folder.
				again := run(ctx, phone, server, code, nil)
				if again.Status != "unexpected folder contents" || again.Sent != 0 {
					t.Fatal(again.Text())
				}
			case "lost-tag":
				if r.Unconfirmed != 1 || r.Retained == 0 || len(r.Samples) != 1 || r.Samples[0].RTT != 0 || !strings.Contains(r.Text(), "1/0/1/0") {
					t.Fatal(r.Text())
				}
			default:
				if r.Status == "complete" || other.Status == "complete" || r.Sent != 0 || r.Consumed != 0 || len(r.Samples) != 0 {
					t.Fatal(r.Text(), other.Text())
				}
				if _, err := os.Stat(filepath.Join(phone.Directory, "field-up.db")); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("unexpected provisioning")
				}
			}
		})
	}
}

func TestReportRetainsMissingAndExactTarget(t *testing.T) {
	r := Report{Samples: []Sample{{Payload: 64, RTT: target}, {Payload: 64, RTT: target + time.Microsecond}, {Payload: 64}}}
	if !strings.Contains(r.Text(), "64  3/2/1/1  200.000  200.000  200.001  200.001  200.001") {
		t.Fatal(r.Text())
	}
}

func TestMessageBinding(t *testing.T) {
	a := trial{binding: "one", key: []byte("synthetic")}
	b := trial{binding: "two", key: a.key}
	sent := string(a.message(1, 2))
	for _, other := range [][]byte{b.message(1, 2), a.message(2, 2), a.message(1, 3)} {
		if string(other) == sent {
			t.Fatal("generation, direction or receipt collision")
		}
	}
}
