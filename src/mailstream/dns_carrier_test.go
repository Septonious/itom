package mailstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func localDNSFixture(t *testing.T, ctx context.Context, n int, probeOnly ...bool) (DNSConfig, *DNSAuthority, []*dns.Server, []byte) {
	t.Helper()
	cfg := DNSConfig{Domain: "t.test", ParallelFeedback:len(probeOnly)>2 && probeOnly[2]}
	packets := make([]net.PacketConn, n)
	for i := range packets {
		pc, e := net.ListenPacket("udp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		packets[i] = pc
		cfg.Resolvers = append(cfg.Resolvers, pc.LocalAddr().String())
		t.Cleanup(func() { pc.Close() })
	}
	key := bytes.Repeat([]byte{7}, 32)
	keys := map[string][]byte{"10000001": key}
	var a *DNSAuthority
	var e error
	if len(probeOnly)>1 && probeOnly[1] {
		a,e=NewDNSFeedbackAuthority(ctx,cfg,keys)
	} else if len(probeOnly) > 0 && probeOnly[0] {
		a, e = NewDNSProbeAuthority(ctx, cfg, keys)
	} else {
		a, e = NewDNSAuthority(ctx, cfg, keys, false)
	}
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(a.Close)
	servers := make([]*dns.Server, n)
	for i, pc := range packets {
		ready := make(chan struct{})
		s := &dns.Server{PacketConn: pc, Handler: a.Handler(), UDPSize: 4096, NotifyStartedFunc: func() { close(ready) }}
		servers[i] = s
		go s.ActivateAndServe()
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("dns startup")
		}
		t.Cleanup(func() { _ = s.Shutdown() })
	}
	return cfg, a, servers, key
}

func waitCondition(t *testing.T, ctx context.Context, f func() bool) {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for !f() {
		select {
		case <-ctx.Done():
			t.Fatal("condition timeout", ctx.Err())
		case <-ticker.C:
		}
	}
}

func TestDNSOnlyRealRev4RoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cfg, authority, _, key := localDNSFixture(t, ctx, 4)
	client, e := NewDNSCarrier(ctx, cfg, "10000001", key, nil, false)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	server := &AuxiliaryLink{Carrier: authority.Carrier("10000001")}
	ready := make(chan *Session, 1)
	ended := make(chan error, 1)
	go func() {
		ended <- Serve(ctx, server, "local-dns-test", key, func(ctx context.Context, network, target string) (net.Conn, error) {
			if target != "echo.test:1" {
				return nil, ErrProtocol
			}
			x, y := net.Pipe()
			go func() { defer y.Close(); _, _ = io.Copy(y, y) }()
			return x, nil
		}, func(s *Session) { ready <- s })
	}()
	s, e := Connect(ctx, &AuxiliaryLink{Carrier: client}, "local-dns-test", key)
	if e != nil {
		t.Fatal("Noise over real DNS", e, client.Status())
	}
	defer s.Close()
	var peer *Session
	select {
	case peer = <-ready:
	case <-ctx.Done():
		t.Fatal("server readiness")
	}
	// DNS-only bootstrap must work before data capacity is known. The
	// established session then supplies the authenticated RX observation.
	waitCondition(t, ctx, func() bool { return authority.Carrier("10000001").Status().DataLimitBPS > 0 })
	conn, e := s.OpenTCP(ctx, "echo.test:1")
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	payload := bytes.Repeat([]byte{4, 5, 6, 7}, 4096)
	done := make(chan error, 1)
	go func() {
		n, e := conn.Write(payload)
		if e == nil && n != len(payload) {
			e = io.ErrShortWrite
		}
		done <- e
	}()
	out := make([]byte, len(payload))
	if _, e = io.ReadFull(conn, out); e != nil {
		t.Fatal(e)
	}
	if e = <-done; e != nil || !bytes.Equal(out, payload) {
		t.Fatal("duplex corrupted", e)
	}
	t.Logf("actual Rev4 UDP/TXT + Noise data path verified %d bytes; state=%+v", len(payload), client.Status())
	if peer.Err() != nil {
		t.Fatal(peer.Err())
	}
	if _, e = authority.dial(10000001, "tcp", "127.0.0.1:22"); !errors.Is(e, ErrProtocol) {
		t.Fatal("unrestricted service dial", e)
	}
	if _, e = authority.dial(10000002, "tcp", "itom.carrier.invalid:1"); !errors.Is(e, ErrProtocol) {
		t.Fatal("wrong user dial", e)
	}
}

func TestDNSLaneFeedbackReservationAndFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := NewPacketLanes(ctx, true)
	defer p.Close()
	a, b := net.Pipe()
	defer b.Close()
	if e := p.Bind(0, a); e != nil {
		t.Fatal(e)
	}
	x, y := net.Pipe()
	defer y.Close()
	if e := p.Bind(feedbackLanes, x); e != nil {
		t.Fatal(e)
	}
	p.SetStatus(AuxiliaryStatus{State: "degraded", Healthy: 1, Total: 4, CapacityBPS: 250000})
	wire := append(header(sealed, SessionID{1}, 1), make([]byte, 17)...)
	if e := p.TrySend(ctx, wire, AuxiliaryInteractive); !errors.Is(e, ErrCapacity) {
		t.Fatal("data admitted during poor conditions", e)
	}
	if e := p.TrySend(ctx, wire, AuxiliaryFeedback); e != nil {
		t.Fatal("feedback blocked", e)
	}
	p.SetStatus(AuxiliaryStatus{State: "failed", Total: 4})
	p.Disconnect()
	if e := p.TrySend(ctx, wire, AuxiliaryFeedback); !errors.Is(e, ErrCapacity) {
		t.Fatal("failed carrier admitted traffic", e)
	}
	select {
	case _, ok := <-p.Receive():
		if !ok {
			t.Fatal("DNS outage closed shared receive channel")
		}
	default:
	}
}

func TestHybridPublicationPolicy(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	aux := NewPacketLanes(ctx, true)
	defer aux.Close()
	for _, i := range []int{0, feedbackLanes} {
		a, b := net.Pipe()
		defer b.Close()
		// Drain actual writes so a queued feedback record cannot hold the
		// test lane indefinitely after its writer has dequeued it.
		go io.Copy(io.Discard, b)
		if e := aux.Bind(i, a); e != nil {
			t.Fatal(e)
		}
	}
	l := &IMAPLink{ctx: ctx}
	l.auxiliary.carrier = aux
	wire := append(header(sealed, SessionID{1}, 1), make([]byte, 17)...)
	calls := 0
	mail := func() error { calls++; return nil }
	aux.SetStatus(AuxiliaryStatus{State: "ready", Healthy: 4, Total: 4, CapacityBPS: 2000000})
	if e := l.sendHybrid(ctx, wire, frameReceipt, true, true, mail); e != nil || calls != 1 {
		t.Fatal("feedback not duplicated", e, calls)
	}
	// recordCharge is the conservative admission upper bound, not the
	// number of bytes actually scheduled by a fresh DNS record writer.
	// Compare scheduled bytes to the actual encoding, while retaining the
	// conservative upper bound for the subsequent DATA admission.
	writer := auxiliaryRecordWriter{}
	encoded, err := writer.appendRecord(nil, wire)
	if err != nil {
		t.Fatal(err)
	}
	// Wait for the complete priority record to be scheduled and the
	// actual interactive admission budget to become available.
	wait, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	waitCondition(t, wait, func() bool {
		aux.mu.Lock()
		defer aux.mu.Unlock()
		aux.refreshBudgetLocked(time.Now())
		return len(aux.queues[AuxiliaryFeedback]) == 0 && aux.feedbackWaiting == 0 &&
			aux.feedbackScheduled >= uint64(len(encoded)) && aux.budget.dataRate > 0 &&
			aux.budget.availableData() >= float64(aux.dataPending+recordCharge(wire))
	})
	if e := l.sendHybrid(ctx, wire, frameData, true, true, mail); e != nil || calls != 1 {
		t.Fatal("fresh data not DNS-first", e, calls)
	}
	if e := l.sendHybrid(ctx, wire, frameData, true, false, mail); e != nil || calls != 2 {
		t.Fatal("retry did not prefer IMAP", e, calls)
	}
	aux.SetStatus(AuxiliaryStatus{State: "failed", Total: 4})
	if e := l.sendHybrid(ctx, wire, frameReceipt, true, true, mail); e != nil || calls != 3 {
		t.Fatal("IMAP fallback", e, calls)
	}
	if e := l.sendHybrid(ctx, wire, frameData, true, true, mail); e != nil || calls != 4 {
		t.Fatal("DATA fallback", e, calls)
	}
}

type probePolicyAux struct {
	err error
	calls int
	class AuxiliaryClass
}
func (a *probePolicyAux) TrySend(_ context.Context, _ []byte, class AuxiliaryClass) error {
	a.calls++
	a.class = class
	return a.err
}
func (a *probePolicyAux) Receive() <-chan []byte { return nil }
func (a *probePolicyAux) Status() AuxiliaryStatus { return AuxiliaryStatus{} }
func (a *probePolicyAux) Close() error { return nil }

func TestHybridApplicationProbePolicy(t *testing.T) {
	ctx := context.Background()
	a := &probePolicyAux{}
	l := &IMAPLink{}
	l.auxiliary.carrier = a
	mailCalls := 0
	mail := func() error { mailCalls++; return nil }
	for _, kind := range []byte{framePing, framePong} {
		a.calls, mailCalls = 0, 0
		a.err = nil
		if err := l.sendHybrid(ctx, nil, kind, true, true, mail); err != nil || a.calls != 1 || a.class != AuxiliaryInteractive || mailCalls != 0 {
			t.Fatalf("fresh application echo did not use interactive policy: %v", err)
		}
		a.calls, mailCalls = 0, 0
		a.err = ErrCapacity
		if err := l.sendHybrid(ctx, nil, kind, true, true, mail); err != nil || a.calls != 1 || mailCalls != 1 {
			t.Fatalf("application echo failed IMAP fallback: %v", err)
		}
		a.calls, mailCalls = 0, 0
		if err := l.sendHybrid(ctx, nil, kind, true, false, mail); err != nil || a.calls != 0 || mailCalls != 1 {
			t.Fatalf("application echo retry did not prefer IMAP: %v", err)
		}
	}
	for _, kind := range []byte{frameAccountPing, frameAccountPong} {
		a.calls, mailCalls = 0, 0
		if err := l.sendHybrid(ctx, nil, kind, true, true, mail); err != nil || a.calls != 0 || mailCalls != 1 {
			t.Fatalf("account probe left its physical mail path: %v", err)
		}
	}
}

func TestAuthenticatedDNSGrant(t *testing.T) {
	cfg := &DNSConfig{Domain: "t.example.invalid", Resolvers: []string{"192.0.2.1", "192.0.2.2"}}
	raw, err := encodeDNSGrant([]byte("a,b"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	ids, got, err := decodeDNSGrant(raw)
	if err != nil || string(ids) != "a,b" || got == nil || got.Domain != cfg.Domain || len(got.Resolvers) != 2 {
		t.Fatal("grant round trip", err)
	}
	if got.HybridData {
		t.Fatal("HybridData must default off in the grant")
	}
	// The hybrid DNS DATA opt-in is server-driven: a server that sets HybridData
	// issues a grant carrying it, so the client attaches a data-capable carrier.
	hybrid := &DNSConfig{Domain: cfg.Domain, Resolvers: cfg.Resolvers, HybridData: true}
	hraw, err := encodeDNSGrant([]byte("a,b"), hybrid)
	if err != nil {
		t.Fatal(err)
	}
	if _, hgot, e := decodeDNSGrant(hraw); e != nil || hgot == nil || !hgot.HybridData {
		t.Fatal("HybridData grant round trip", e)
	}
	_, got, err = decodeDNSGrant([]byte("a,b"))
	if err != nil || got != nil {
		t.Fatal("disabled config", err)
	}
	for _, raw := range [][]byte{[]byte("a,b\x00"), []byte("a,b\x00{}"), []byte("a,b\x00{}{}")} {
		if _, _, e := decodeDNSGrant(raw); e == nil {
			t.Fatal("invalid DNS config accepted")
		}
	}
}

func TestHybridRealCarrierFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cfg, authority, servers, key := localDNSFixture(t, ctx, 4)
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 2)
	server, e := NewIMAPLink(ctx, "hybrid-real", accounts, false)
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	client, e := NewStagedStoredIMAPLink(ctx, "hybrid-real", accounts, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	if e = server.SetAuxiliary(authority.Carrier("10000001")); e != nil {
		t.Fatal(e)
	}
	var carrier *DNSCarrier
	var hookErr error
	client.SetDNSStartup(func(startup context.Context, c *DNSConfig) {
		if c == nil || c.Domain != cfg.Domain || !slices.Equal(c.Resolvers, cfg.Resolvers) {
			hookErr = ErrProtocol
			return
		}
		carrier, hookErr = NewDNSCarrier(ctx, *c, "10000001", key, nil, true)
		if hookErr != nil {
			return
		}
		hookErr = client.SetAuxiliary(carrier)
		if hookErr != nil {
			carrier.Close()
			return
		}
		hookErr = carrier.WaitReady(startup)
	})
	ids := []string{accounts[0].ID, accounts[1].ID}
	ready := make(chan *Session, 1)
	go ServeWithOptions(ctx, server, "hybrid-real", key, func(ctx context.Context, network, target string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
		return a, nil
	}, ServerOptions{AdaptiveAccounts: true, AccountCeiling: func(int) {}, DNS: &cfg, InitialAccountGrant: func() []string { return ids }, Connected: func(s *Session) { ready <- s }})
	session, e := ConnectAdaptive(ctx, client, "hybrid-real", key, 2)
	if e != nil {
		t.Fatal("startup", e, hookErr, client.Snapshot())
	}
	defer session.Close()
	if hookErr != nil || carrier == nil {
		t.Fatal("DNS startup hook", hookErr)
	}
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	conn, e := session.OpenTCP(ctx, "echo.test:1")
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	roundtrip := func(label string) {
		t.Helper()
		want := []byte(label)
		conn.SetDeadline(time.Now().Add(8 * time.Second))
		if _, e := conn.Write(want); e != nil {
			t.Fatal(e)
		}
		got := make([]byte, len(want))
		if _, e := io.ReadFull(conn, got); e != nil || !bytes.Equal(got, want) {
			t.Fatal("echo", e, got)
		}
	}
	waitCondition(t, ctx, func() bool { return authority.Carrier("10000001").Status().DataLimitBPS > 0 })
	waitCondition(t, ctx, func() bool {
		status := carrier.Status()
		return status.FeedbackLanesOpen == 1 && status.InteractiveLanesOpen == 1 && status.BulkLanesOpen == 1
	})
	before := carrier.Status()
	if before.WireQPSLimit != hybridDNSWireQPS {
		t.Fatalf("missing shared wire ceiling: %+v", before)
	}
	idleStart := time.Now()
	time.Sleep(6 * time.Second)
	after := carrier.Status()
	limit := uint64(time.Since(idleStart).Seconds()*float64(hybridDNSWireQPS)) + 10 // allow the 250ms status snapshot lag
	if after.EngineGeneration != before.EngineGeneration || after.State != "ready" || after.WireAttempts < before.WireAttempts || after.WireAttempts-before.WireAttempts > limit {
		t.Fatalf("idle hybrid pacing or readiness regression: before=%+v after=%+v limit=%d", before, after, limit)
	}
	if after.FeedbackLanesOpen != 1 || after.InteractiveLanesOpen != 1 || after.BulkLanesOpen != 1 {
		t.Fatalf("unexpected idle lane count: %+v", after)
	}
	t.Logf("idle interval: %d physical attempts in %v", after.WireAttempts-before.WireAttempts, time.Since(idleStart))
	if rtt, err := session.Ping(ctx); err != nil || rtt <= 0 {
		t.Fatalf("hybrid application echo: %v %v", rtt, err)
	}
	roundtrip("hybrid before outage")
	// Actual DNS sockets are stopped; the application stream must stay alive.
	for _, s := range servers {
		_ = s.Shutdown()
	}
	roundtrip("same stream after DNS outage")
	waitCondition(t, ctx, func() bool {
		status := carrier.Status()
		return status.State == "connecting" || status.State == "failed"
	})
	if rtt, err := session.Ping(ctx); err != nil || rtt <= 0 {
		t.Fatalf("application echo after DNS outage: %v %v", rtt, err)
	}
	waitCondition(t, ctx, func() bool { return authority.Carrier("10000001").Status().DataLimitBPS == 0 })
	waitCondition(t, ctx, func() bool { return carrier.Status().State == "failed" })
	failed := carrier.Status()
	if failed.PreviousGeneration == nil || failed.PreviousGeneration.WireReplies == 0 || failed.WireQPSLimit > hybridDNSWireQPS {
		t.Fatalf("lost previous DNS failure diagnostics: %+v", failed)
	}
	if session.Err() != nil {
		t.Fatal(session.Err())
	}
	t.Log("real TLS IMAP and Rev4 DNS used one authenticated session; existing stream survived DNS socket shutdown")
}

func TestDNSInsufficientRecoveryLatchesOff(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, _, servers, key := localDNSFixture(t, ctx, 4)
	for _, s := range servers[1:] {
		if e := s.Shutdown(); e != nil {
			t.Fatal(e)
		}
	}
	carrier, e := NewDNSCarrier(ctx, cfg, "10000001", key, nil, true)
	if e != nil {
		t.Fatal(e)
	}
	defer carrier.Close()
	waitCondition(t, ctx, func() bool { return carrier.Status().State == "failed" })
	if carrier.HasLane(0) {
		t.Fatal("insufficient recovery retained a feedback lane")
	}
	wire := append(header(sealed, SessionID{1}, 1), make([]byte, 17)...)
	if e = carrier.TrySend(ctx, wire, AuxiliaryFeedback); !errors.Is(e, ErrCapacity) {
		t.Fatal("latched carrier accepted packet", e)
	}
	t.Log("one of four real resolver endpoints survived: carrier latched off after retry")
}

// Server-decided carrier mode changes sendHybrid routing; mail stays the
// fallback and Hybrid keeps the pre-existing behavior.
func TestCarrierModeRouting(t *testing.T) {
	ctx := context.Background()
	a := &probePolicyAux{}
	l := &IMAPLink{}
	l.auxiliary.carrier = a
	mailCalls := 0
	mail := func() error { mailCalls++; return nil }
	reset := func() { a.calls, mailCalls, a.err, a.class = 0, 0, nil, AuxiliaryFeedback }

	// Hybrid: non-priority DATA is mail-first, DNS untouched.
	l.SetCarrierMode(CarrierHybrid)
	reset()
	if err := l.sendHybrid(ctx, nil, frameData, false, false, mail); err != nil || a.calls != 0 || mailCalls != 1 {
		t.Fatalf("hybrid non-priority should be mail-first: calls=%d mail=%d err=%v", a.calls, mailCalls, err)
	}

	// IMAPOnly: even priority first DATA never touches DNS.
	l.SetCarrierMode(CarrierIMAPOnly)
	reset()
	if err := l.sendHybrid(ctx, nil, frameData, true, true, mail); err != nil || a.calls != 0 || mailCalls != 1 {
		t.Fatalf("imap-only must not use DNS: calls=%d mail=%d err=%v", a.calls, mailCalls, err)
	}

	// DNSOnly: non-priority DATA goes DNS-first as bulk, no mail when admitted.
	l.SetCarrierMode(CarrierDNSOnly)
	reset()
	if err := l.sendHybrid(ctx, nil, frameData, false, false, mail); err != nil || a.calls != 1 || a.class != AuxiliaryBulk || mailCalls != 0 {
		t.Fatalf("dns-only bulk routing wrong: calls=%d class=%d mail=%d err=%v", a.calls, a.class, mailCalls, err)
	}

	// DNSOnly priority DATA goes DNS-first as interactive.
	reset()
	if err := l.sendHybrid(ctx, nil, frameData, true, true, mail); err != nil || a.calls != 1 || a.class != AuxiliaryInteractive || mailCalls != 0 {
		t.Fatalf("dns-only interactive routing wrong: calls=%d class=%d mail=%d err=%v", a.calls, a.class, mailCalls, err)
	}

	// DNSOnly falls back to mail when the DNS lane refuses admission.
	reset()
	a.err = ErrCapacity
	if err := l.sendHybrid(ctx, nil, frameData, false, false, mail); err != nil || a.calls != 1 || mailCalls != 1 {
		t.Fatalf("dns-only must fall back to mail: calls=%d mail=%d err=%v", a.calls, mailCalls, err)
	}
}

func TestDeriveCarrierMode(t *testing.T) {
	ready := AuxiliaryStatus{State: "ready", Total: 4, Healthy: 3, CapacityBPS: 1_000_000}
	if m := DeriveCarrierMode(false, ready); m != CarrierHybrid {
		t.Fatalf("healthy + not at floor should be hybrid, got %d", m)
	}
	if m := DeriveCarrierMode(true, ready); m != CarrierDNSOnly {
		t.Fatalf("healthy + at floor should be dns-only, got %d", m)
	}
	for _, bad := range []AuxiliaryStatus{
		{State: "degraded", Total: 4, Healthy: 3, CapacityBPS: 1_000_000}, // not ready
		{State: "ready", Total: 4, Healthy: 1, CapacityBPS: 1_000_000},    // lost quorum
		{State: "ready", Total: 4, Healthy: 3, CapacityBPS: 0},            // no capacity
		{State: "ready", Total: 0, Healthy: 0, CapacityBPS: 1_000_000},    // no resolvers
	} {
		if m := DeriveCarrierMode(true, bad); m != CarrierIMAPOnly {
			t.Fatalf("unhealthy DNS must force imap-only, got %d for %+v", m, bad)
		}
	}
}

func TestGrantFrameCarriesMode(t *testing.T) {
	ids := []string{"a01", "a02", "a03"}
	for _, m := range []CarrierMode{CarrierHybrid, CarrierIMAPOnly, CarrierDNSOnly} {
		mode, got, err := decodeGrant(encodeGrant(m, ids))
		if err != nil || mode != m || len(got) != 3 || got[0] != "a01" || got[2] != "a03" {
			t.Fatalf("round-trip failed for mode %d: mode=%d ids=%v err=%v", m, mode, got, err)
		}
	}
	// An out-of-range mode byte is rejected, not silently accepted.
	if _, _, err := decodeGrant([]byte{9, 'a'}); err == nil {
		t.Fatal("invalid mode byte accepted")
	}
	if _, _, err := decodeGrant(nil); err == nil {
		t.Fatal("empty grant data accepted")
	}
}
