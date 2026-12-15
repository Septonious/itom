package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"sync"
	"time"

	"itom.local/core/netroute"
	"itom.local/core/tunnel"
)

// MailProviderTest is a foreground diagnostic handle. Constructing it validates
// the existing profile and settings without starting a VPN or dialing anything.
type MailProviderTest struct {
	mu      sync.Mutex
	report  tunnel.MailProviderTestReport
	ctx     context.Context
	stop    context.CancelFunc
	started bool
	done    chan struct{}
	cfg     config
	dir     string
}

var mailProviderOwner struct {
	sync.Mutex
	normalClients int
	test          *MailProviderTest
}

// The caller passes the same directory it would use for a normal native Client.
// This keeps durable retention accounting shared across the two entry points.
func NewMailProviderTest(runtimeJSON, dir string) (*MailProviderTest, error) {
	var cfg config
	if len(runtimeJSON) > 1<<20 || dir == "" || json.Unmarshal([]byte(runtimeJSON), &cfg) != nil {
		return nil, errors.New("MAIL_PROVIDER_TEST_CONFIG")
	}
	if cfg.Profile.Kind == "itom-android" {
		cfg.Profile.Kind = "itom-imap-probe"
	}
	cfg.Profile.DNS = nil
	if err := tunnel.ValidateMailProviderTestProfile(cfg.Profile); err != nil {
		return nil, errors.New("MAIL_PROVIDER_TEST_CONFIG")
	}
	settings := defaultDNSSettings()
	if cfg.DNSResolver != nil {
		settings = *cfg.DNSResolver
	}
	settings.ITOMFallback = false
	if err := settings.validate(); err != nil {
		return nil, errors.New("MAIL_PROVIDER_TEST_DNS")
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &MailProviderTest{
		report: tunnel.NewMailProviderTestReport(), ctx: ctx, stop: cancel, done: make(chan struct{}),
		cfg: config{Profile: cfg.Profile, DNSResolver: &settings}, dir: filepath.Join(dir, "transport"),
	}, nil
}

// Run blocks through transport cleanup. Android calls it on a worker thread.
func (t *MailProviderTest) Run() {
	t.mu.Lock()
	if t.started {
		t.mu.Unlock()
		<-t.done
		return
	}
	t.started = true
	cfg, dir := t.cfg, t.dir
	t.cfg = config{}
	t.mu.Unlock()
	defer t.stop()
	defer func() {
		mailProviderOwner.Lock()
		if mailProviderOwner.test == t {
			mailProviderOwner.test = nil
		}
		close(t.done)
		mailProviderOwner.Unlock()
	}()
	if t.ctx.Err() != nil {
		t.finish("cancelled", "cancelled")
		return
	}
	mailProviderOwner.Lock()
	if mailProviderOwner.normalClients != 0 || mailProviderOwner.test != nil {
		mailProviderOwner.Unlock()
		t.finish("failed", "native_busy")
		return
	}
	mailProviderOwner.test = t
	mailProviderOwner.Unlock()

	dialer := &netroute.Dialer{Socket: net.Dialer{Timeout: 20 * time.Second}}
	resolver, err := newDNSResolver(*cfg.DNSResolver, dialer.Socket.DialContext, nil)
	if err != nil {
		t.finish("failed", "resolver_config")
		return
	}
	defer resolver.endBearer()
	dialer.Lookup = resolver.mailLookup
	tunnel.RunMailProviderTest(t.ctx, cfg.Profile, dir, tunnel.NetworkDial(dialer), func(report tunnel.MailProviderTestReport) {
		t.mu.Lock()
		t.report = report
		t.mu.Unlock()
	})
}

func (t *MailProviderTest) finish(state, reason string) {
	t.mu.Lock()
	t.report.State, t.report.Error = state, reason
	t.report.SkippedCases = t.report.TotalCases - t.report.CompletedCases
	t.mu.Unlock()
}

// Cancel is safe before and during Run, including during provider login.
func (t *MailProviderTest) Cancel() {
	t.stop()
	t.mu.Lock()
	if !t.started {
		t.report.State, t.report.Error = "cancelled", "cancelled"
		t.report.SkippedCases = t.report.TotalCases
		t.cfg = config{}
	}
	t.mu.Unlock()
}

func (t *MailProviderTest) Snapshot() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	raw, _ := json.Marshal(t.report)
	return string(raw)
}

func reserveNativeMailClient() func() {
	mailProviderOwner.Lock()
	mailProviderOwner.normalClients++
	current := mailProviderOwner.test
	mailProviderOwner.Unlock()
	if current != nil {
		current.Cancel()
		<-current.done
	}
	return sync.OnceFunc(func() {
		mailProviderOwner.Lock()
		mailProviderOwner.normalClients--
		mailProviderOwner.Unlock()
	})
}
