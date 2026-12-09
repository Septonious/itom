package mailstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestHybridFeedbackAuthenticatedCopies(t *testing.T) { testHybridFeedbackMode(t,false,false) }
func TestHybridParallelFeedback(t *testing.T) { testHybridFeedbackMode(t,true,false) }
func TestHybridFeedbackRecoversAfterOutage(t *testing.T) { testHybridFeedbackMode(t,false,true) }

func testHybridFeedbackMode(t *testing.T,parallel,recoverDNS bool) {
	t.Helper()
	timeout:=45*time.Second
	if recoverDNS {timeout=90*time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cfg, authority, resolvers, key := localDNSFixture(t, ctx, 4, true, true,parallel)

	// A valid UID still cannot open a packet lane on a coexistence authority.
	if authority.Carrier("10000001") != nil {
		t.Fatal("probe-only authority created a publication service")
	}
	if conn, err := authority.dial(10000001, "tcp", "itom.carrier.invalid:1"); !errors.Is(err, ErrProtocol) {
		if conn != nil {
			conn.Close()
		}
		t.Fatal("probe-only authority admitted a byte stream", err)
	}

	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 2)
	server, err := NewIMAPLink(ctx, "coexistence", accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := NewStagedStoredIMAPLink(ctx, "coexistence", accounts, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	grant := make(chan *DNSConfig, 1)
	client.SetDNSStartup(func(_ context.Context, c *DNSConfig) { grant <- c })
	ids := []string{accounts[0].ID, accounts[1].ID}
	ready := make(chan *Session, 1)
	go ServeWithOptions(ctx, server, "coexistence", key, func(ctx context.Context, network, target string) (net.Conn, error) {
        if network=="tcp" && target==pathProbeTarget {return fixturePathEcho(ctx,1),nil}
		a, b := net.Pipe()
		go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
		return a, nil
	}, ServerOptions{AdaptiveAccounts:true, AccountCeiling:func(int){}, DNS:&cfg,
		InitialAccountGrant:func() []string {return ids}, Connected:func(s *Session){authority.BindFeedbackSession("10000001",s);ready <- s}})
	session, err := ConnectAdaptive(ctx, client, "coexistence", key, 2)
	if err != nil {
		t.Fatal("independent IMAP startup", err)
	}
	defer session.Close()
	var peer *Session
	select {
	case peer = <-ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var granted *DNSConfig
	select {
	case granted = <-grant:
	case <-ctx.Done():
		t.Fatal("missing authenticated DNS grant")
	}
	if granted == nil || granted.Domain != cfg.Domain || granted.ParallelFeedback!=parallel {
		t.Fatal("invalid DNS grant")
	}
	conn, err := session.OpenTCP(ctx, "echo.test:1")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	echo := func(label string, size int) {
		t.Helper()
		want := bytes.Repeat([]byte{7}, size)
		if err := conn.SetDeadline(time.Now().Add(8*time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(want); err != nil {
			t.Fatalf("%s write: %v", label, err)
		}
		got := make([]byte, len(want))
		if _, err := io.ReadFull(conn, got); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s echo: %v", label, err)
		}
		if rtt, err := session.Ping(ctx); err != nil || rtt <= 0 {
			t.Fatalf("%s authenticated ingress control echo: %v %v", label, rtt, err)
		}
	}
	// The production startup order: verify the primary application path first.
	echo("before DNS", 16384)
	fixtureMailPathRTT(t,ctx,session,"")
	if authority.Stats().TXTQueries != 0 {
		t.Fatal("DNS started before primary path verification")
	}
	monitor, err := NewDNSFeedbackMonitor(ctx, *granted, "10000001", key, nil,session)
	if err != nil {
		t.Fatal(err)
	}
	defer monitor.Close()
	waitCondition(t, ctx, func() bool {
		s := monitor.Status()
		return s.State == "ready" && s.ProbeSamples >= 2
	})
	s := monitor.Status()
	if s.Mode != "feedback" || s.ProbeRTTMillis <= 0 || s.WireReplies == 0 || s.Healthy != 4 ||
		s.CapacityBPS != 0 || s.DataLimitBPS != 0 || s.DataScheduledBytes != 0 ||
		s.FeedbackLanesOpen != 0 || s.InteractiveLanesOpen != 0 || s.BulkLanesOpen != 0 ||
		client.auxConfigured() || server.auxConfigured() {
		t.Fatalf("coexistence leaked into application scheduling: %+v", s)
	}
	delivered:=func()bool {
		c,p:=session.DNSFeedbackStats(),peer.DNSFeedbackStats()
		if c.Parallel!=parallel || p.Parallel!=parallel {return false}
		if parallel {return c.ParallelOffered>0 && p.ParallelOffered>0 && c.Received>0 && p.Received>0}
		return c.MailAvoided>0 && p.MailAvoided>0
	}
	for i:=0;i<8;i++ {
		echo("during authenticated DNS feedback",4096)
		time.Sleep(100*time.Millisecond)
		if delivered() {break}
	}
	waitCondition(t,ctx,delivered)
	fixtureMailPathRTT(t,ctx,session,"")
	fixtureMailPathRTT(t,ctx,session,ids[0])
	if parallel && (session.DNSFeedbackStats().MailAvoided!=0 || peer.DNSFeedbackStats().MailAvoided!=0 || session.DNSFeedbackStats().MailFallback!=0 || peer.DNSFeedbackStats().MailFallback!=0) {t.Fatal("parallel mode created speculative mail suppression or fallback debt")}
	if authority.Stats().WireTxBytes==0 || monitor.Status().WireTxBytes==0 || monitor.Status().WireQPSLimit!=feedbackWireQPS {
		t.Fatal("wire budget telemetry missing")
	}
	beforeOutage:=monitor.Status()
	for _, resolver := range resolvers {
		_ = resolver.Shutdown()
	}
	waitCondition(t, ctx, func() bool { return monitor.Status().ProbeFailures > beforeOutage.ProbeFailures })
	echo("after complete DNS outage", 4096)
	fixtureMailPathRTT(t,ctx,session,"")
	if session.Err() != nil {
		t.Fatal(session.Err())
	}
	if recoverDNS {
		// Force the monitor past the failed engine, then restore the same
		// UDP endpoints. IMAP must keep the original logical session alive.
		waitCondition(t,ctx,func()bool {
			st:=monitor.Status()
			return st.EngineGeneration>beforeOutage.EngineGeneration || st.State=="connecting" && st.ProbeFailures>=beforeOutage.ProbeFailures+3
		})
		for _,addr:=range cfg.Resolvers {
			pc,e:=net.ListenPacket("udp",addr)
			if e!=nil {t.Fatal("restore resolver",e)}
			started:=make(chan struct{})
			srv:=&dns.Server{PacketConn:pc,Handler:authority.Handler(),UDPSize:4096,NotifyStartedFunc:func(){close(started)}}
			go srv.ActivateAndServe()
			t.Cleanup(func(){_ = srv.Shutdown();_ = pc.Close()})
			select {case <-started:case <-ctx.Done():t.Fatal(ctx.Err())}
		}
		waitCondition(t,ctx,func()bool{
			st:=monitor.Status()
			return st.State=="ready" && st.FeedbackAdmissible && st.EngineGeneration>beforeOutage.EngineGeneration
		})
		if monitor.Status().WireQPSLimit!=feedbackWireQPS {t.Fatal("physical ceiling did not recover",monitor.Status())}
		c0,p0:=session.DNSFeedbackStats().MailAvoided,peer.DNSFeedbackStats().MailAvoided
		for range 8 {
			echo("after restored DNS",4096)
			time.Sleep(100*time.Millisecond)
			if session.DNSFeedbackStats().MailAvoided>c0 && peer.DNSFeedbackStats().MailAvoided>p0 {break}
		}
		waitCondition(t,ctx,func()bool{return session.DNSFeedbackStats().MailAvoided>c0 && peer.DNSFeedbackStats().MailAvoided>p0})
		fixtureMailPathRTT(t,ctx,session,"")
		if session.Err()!=nil || peer.Err()!=nil {t.Fatal("session failed after recovery",session.Err(),peer.Err())}
	}
	t.Logf("feedback mode parallel=%t recovery=%t verified through DNS outage; DNS=%+v",parallel,recoverDNS,monitor.Status())
}
