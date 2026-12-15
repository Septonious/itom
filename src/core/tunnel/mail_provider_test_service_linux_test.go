//go:build linux

package tunnel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
	"itom.local/core/wire"
	"itom.local/mailstream"
)

func TestMailProviderDiagnosticTLSUsesOnlyInternalEcho(t *testing.T) {
	exerciseMailProviderDiagnosticTLS(t, false, 20*time.Second)
}

func TestMailProviderDiagnosticFullGridTLS(t *testing.T) {
	if testing.Short() || os.Getenv("ITOM_TEST_PROVIDER_GRID") != "1" {
		t.Skip("set ITOM_TEST_PROVIDER_GRID=1 to run the full synthetic provider matrix")
	}
	exerciseMailProviderDiagnosticTLS(t, true, 150*time.Second)
}

func exerciseMailProviderDiagnosticTLS(t *testing.T, fullGrid bool, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cert, pem := fixtureCertificate(t, []string{"localhost"}, []net.IP{net.ParseIP("127.0.0.1")})
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("fixture trust unavailable")
	}
	clientTLS := &tls.Config{RootCAs: roots}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	backend := imapmemserver.New()
	account := servercfg.Account{ID: "a01", Mail: mailbox.Config{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, TLS: "tls", Username: "synthetic1", Password: "fixture-only"}}
	second := account
	second.ID, second.Mail.Username = "a02", "synthetic2"
	for _, a := range []servercfg.Account{account, second} {
		backend.AddUser(imapmemserver.NewUser(a.Mail.Username, a.Mail.Password))
	}
	provider := imapserver.New(&imapserver.Options{Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}}, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return backend.NewSession(), nil, nil
	}})
	providerDone := make(chan error, 1)
	go func() { providerDone <- provider.Serve(listener) }()
	defer func() { _ = provider.Close(); <-providerDone }()
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()

	p := servercfg.Profile{Schema: 1, Kind: "itom-imap-probe", Server: wire.ID{1}, Provider: "fixture", Accounts: []servercfg.Account{account, second}, User: servercfg.User{
		ID: "12345678", Name: "fixture", Enabled: true, Key: strings.Repeat("17", 32), Up: "itom-fixture-up", Down: "itom-fixture-down",
	}}
	accounts, key, err := profileAccounts(p, &net.Dialer{}, clientTLS)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(key)
	id := profileIdentity(p)
	root := t.TempDir()
	link, err := mailstream.NewStoredIMAPLink(ctx, id, accounts, false, filepath.Join(root, "primary"))
	if err != nil {
		t.Fatal(err)
	}
	serverDone := make(chan error, 1)
	var echoOpens, forbiddenOpens atomic.Int32
	dns := &mailstream.DNSConfig{Domain: "probe.example.net", Resolvers: []string{udp.LocalAddr().String()}, HybridData: true}
	if err := dns.Validate(); err != nil {
		t.Fatal(err)
	}
	go func() {
		serverDone <- mailstream.ServeWithOptions(ctx, link, id, key, func(ctx context.Context, network, target string) (net.Conn, error) {
			if network != "tcp" || target != pathHost+":1" {
				forbiddenOpens.Add(1)
				return nil, errors.New("non-test target")
			}
			echoOpens.Add(1)
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				stop := context.AfterFunc(ctx, func() { _ = b.Close() })
				defer stop()
				_, _ = io.Copy(b, b)
			}()
			return a, nil
		}, mailstream.ServerOptions{
			DNS: dns, AdaptiveAccounts: true, AccountCeiling: func(int) {},
			InitialAccountGrant: func() []string { return []string{"a01", "a02"} },
		})
	}()
	defer func() {
		cancel()
		_ = link.Close()
		<-serverDone
	}()
	clientDir := filepath.Join(root, "client")
	if err := os.Mkdir(clientDir, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(clientDir, TraceBase)
	if err := os.WriteFile(sentinel, []byte("previous trace"), 0600); err != nil {
		t.Fatal(err)
	}
	diagnostic, stopDiagnostic := context.WithCancel(ctx)
	defer stopDiagnostic()
	var final MailProviderTestReport
	runMailProviderTest(diagnostic, p, clientDir, &net.Dialer{}, clientTLS, func(report MailProviderTestReport) {
		final = report
		if !fullGrid && report.VerifiedCases == 1 {
			stopDiagnostic()
		}
	})
	if forbiddenOpens.Load() != 0 || final.Accounts != 2 {
		t.Fatalf("fixture used an unexpected target or grant: forbidden=%d accounts=%d", forbiddenOpens.Load(), final.Accounts)
	}
	if fullGrid {
		verified, attempted, observedAppends := 0, 0, uint64(0)
		for _, cell := range final.Cases {
			verified += cell.Verified
			attempted += cell.Attempts
			observedAppends += cell.DataAppendsDelta + cell.ControlAppendsDelta
			if cell.Verified != cell.Planned {
				t.Logf("unverified case %+v", cell)
			}
		}
		t.Logf("state=%s elapsed_ms=%d cases=%d echoes=%d attempted=%d bytes_per_direction=%d recommendations=%d", final.State, final.ElapsedMS, final.VerifiedCases, verified, attempted, final.VerifiedBytesPerDirection, len(final.Recommendations))
		if final.State != "complete" || !final.FullCoverage || final.VerifiedCases != 72 || verified != 504 || attempted != 504 || observedAppends == 0 || final.FailedCases != 0 || final.SkippedCases != 0 || final.VerifiedBytesPerDirection != 30_964_500 || len(final.Recommendations) != 6 || echoOpens.Load() != 337 {
			t.Fatalf("full provider diagnostic did not verify: state=%s error=%s failed=%d skipped=%d opens=%d", final.State, final.Error, final.FailedCases, final.SkippedCases, echoOpens.Load())
		}
	} else if final.State != "cancelled" || final.FullCoverage || final.VerifiedCases != 1 || len(final.Recommendations) != 0 || echoOpens.Load() != 1+mailProviderRounds {
		t.Fatalf("fixture did not stop after the intended case: state=%s error=%s cases=%d opens=%d", final.State, final.Error, final.VerifiedCases, echoOpens.Load())
	}

	if raw, err := os.ReadFile(sentinel); err != nil || string(raw) != "previous trace" {
		t.Fatalf("diagnostic altered prior trace: %v", err)
	}
	if err := udp.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if n, _, err := udp.ReadFromUDP(make([]byte, 1024)); n != 0 || err == nil {
		t.Fatal("diagnostic used the granted DNS carrier")
	}
	// The same transport directory must be usable immediately after cleanup.
	client, err := StartClientWithOptions(ctx, p, clientDir, &net.Dialer{}, ClientOptions{mailProviderTest: true, TLSConfig: clientTLS})
	if err != nil {
		t.Fatalf("diagnostic kept a transport reservation: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
}
