package measure

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

func TestPublicOnlyAndFullCopy(t *testing.T) {
	c, stop := fixture(t)
	defer stop()
	c.Mode = "auto"
	c.Accounts = nil
	r := Run(context.Background(), c, nil)
	if r.Result != "ok" || len(r.PreAuth[-1]) == 0 || len(r.Capabilities) != 0 || len(r.Groups) != 0 {
		t.Fatalf("public probe: %s", Text(r))
	}
	for i := 0; i < 1500; i++ {
		r.Samples = append(r.Samples, Sample{Phase: "unique-final-sample", Result: "ok"})
	}
	text := Text(r)
	if len(text) <= 25000 || strings.Count(text, "unique-final-sample") != 1500 {
		t.Fatal("copy field truncated")
	}
}

func TestAutomaticRealTLS(t *testing.T) {
	c, stop := fixture(t)
	defer stop()
	c.Mode = "auto"
	c.Sizes = []int{64, 512}
	c.Samples = 1
	c.Messages = 1
	c.TimeoutSec = 90
	c.QuietSeconds = 1
	c.Accounts = append([]Account{{"unusable-user", "invalid-password"}}, c.Accounts...)
	r := Run(context.Background(), c, nil)
	if r.Result != "completed-with-warnings" {
		t.Fatalf("expected one failed account, got %s, %v", r.Result, r.Warnings)
	}
	if len(r.Warnings) != 1 {
		t.Errorf("unexpected additional failures: %v", r.Warnings)
	}
	if len(r.Capabilities) != 2 || len(r.Publications) == 0 || len(r.Load) != 18 {
		t.Fatalf("missing measurements: caps %v pub %d windows %d", r.Capabilities, len(r.Publications), len(r.Load))
	}
	for _, name := range []string{"same-device-two-leg-echo", "literal-sync-small", "first-noop-after-quiet"} {
		ok := false
		for _, s := range r.Samples {
			if s.Phase == name && s.Account == 1 && s.Result == "ok" {
				ok = true
			}
		}
		if !ok {
			t.Errorf("missing %s", name)
		}
	}
	for _, p := range r.Publications {
		if p.Append != "ok" || p.Verify != "ok" || p.BodyMS == nil || p.SeenMinusTagMS == nil {
			t.Fatalf("incomplete correlated row %+v", p)
		}
	}
	for _, w := range r.Load {
		if w.TargetBPS == 0 && w.VerifiedBytes != 0 || w.TargetBPS != 0 && w.VerifiedBytes == 0 {
			t.Fatalf("incorrect workload %+v", w)
		}
	}
	seen := map[string]bool{}
	for _, g := range r.Groups {
		if g.Result != "ok" {
			t.Fatal(g)
		}
		seen[g.Layout] = true
		for _, a := range g.Accounts {
			if a == 0 {
				t.Fatal("failed login reused")
			}
		}
	}
	if !seen["same-login"] || !seen["spread"] {
		t.Fatal("missing concurrency comparison")
	}
	for _, rep := range []string{Text(r), JSON(r)} {
		for _, s := range []string{"probe1", "test-password", "invalid-password", "unusable-user"} {
			if strings.Contains(rep, s) {
				t.Fatal("credentials in output")
			}
		}
	}
}

func TestAutomaticPeerParameters(t *testing.T) {
	c, stop := fixture(t)
	defer stop()
	c.Accounts = c.Accounts[:1]
	c.Mode = "peer"
	c.Token = NewToken()
	c.Samples = 2
	c.Sizes = []int{64, 512}
	c.Encoding = "ascii"
	ready := make(chan struct{})
	finished := make(chan Report, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go func() {
		finished <- Run(ctx, c, func(s string) {
			if strings.HasPrefix(s, "READY") {
				close(ready)
			}
		})
	}()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("peer not ready")
	}
	phone := c
	phone.Mode = "auto"
	phone.Sizes = []int{4096}
	phone.Samples = 5
	phone.Encoding = "base64"
	l := &collector{start: time.Now(), r: Report{PreAuth: map[int][]string{}, Capabilities: map[int][]string{}}}
	plan, e := peerPlan(ctx, phone, l)
	if e != nil {
		t.Fatal(e)
	}
	if plan.Samples != 2 || plan.Sizes[0] != 64 || plan.Encoding != "ascii" || plan.Mode != "echo" {
		t.Fatal("peer parameters not applied")
	}
	if e = echoRun(ctx, plan, l, func(string) {}); e != nil {
		t.Fatal(e)
	}
	if r := <-finished; r.Result != "ok" {
		t.Fatal(r.Result)
	}
}

// Delay the server's APPEND response after publication. The reader must finish
// its independent observation and body verification before that response.
type delayedTagSession struct{ imapserver.SessionIMAP4rev2 }

func (s delayedTagSession) Append(box string, r imap.LiteralReader, opts *imap.AppendOptions) (*imap.AppendData, error) {
	data, err := s.SessionIMAP4rev2.Append(box, r, opts)
	if err == nil {
		time.Sleep(350 * time.Millisecond)
	}
	return data, err
}

func testCollector() *collector {
	return &collector{start: time.Now(), r: Report{PreAuth: map[int][]string{}, Capabilities: map[int][]string{}}}
}

func TestVisibleBeforeAppendTag(t *testing.T) {
	c, close := fixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return delayedTagSession{s.(imapserver.SessionIMAP4rev2)}
	})
	defer close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l := testCollector()
	p, e := newPair(ctx, c, l, 0, 0, 1, "RAWINFRA-"+NewToken(), true)
	if e != nil {
		t.Fatal(e)
	}
	defer p.close(l)
	if e = publication(ctx, c, l, p, 1, 512, "SEARCH"); e != nil {
		t.Fatal(e)
	}
	row := l.r.Publications[0]
	if row.SeenMinusTagMS == nil || *row.SeenMinusTagMS >= 0 || row.BodyMS == nil || *row.BodyMS >= *row.TagMS {
		t.Fatalf("reader waited for writer tag: %+v", row)
	}
}

func TestLoadedLatencyAndSocketLifecycle(t *testing.T) {
	c, close := fixture(t)
	defer close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.Mode = "auto"
	c.Messages = 4
	c.MaxConnections = 6
	l := testCollector()
	if e := group(ctx, c, l, 2, 65536, []int{0, 1}, "spread"); e != nil {
		t.Fatal(e)
	}
	if len(l.r.Groups) != 3 {
		t.Fatal(l.r.Groups)
	}
	phases := map[string]bool{}
	for _, p := range l.r.Publications {
		if p.Verify == "ok" && strings.HasPrefix(p.Condition, "transfer/spread/2/65536/") {
			phases[p.Condition] = true
		}
	}
	if len(phases) != 3 {
		t.Fatalf("bulk phases with verified observer samples: %v", phases)
	}
	sockets := map[uint64][]SocketSample{}
	for _, s := range l.r.Sockets {
		sockets[s.ID] = append(sockets[s.ID], s)
	}
	if len(sockets) != 6 {
		t.Fatalf("sockets used: %d", len(sockets))
	}
	for _, ss := range sockets {
		if len(ss) != 2 || ss[1].When != "close" || ss[1].RX == 0 || ss[1].TX == 0 {
			t.Fatalf("incomplete socket counters: %+v", ss)
		}
	}
}
