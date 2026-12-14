package mailstream

import (
	"slices"
	"testing"
	"time"
)

func readerLink(t *testing.T, client bool, now time.Time) *IMAPLink {
	l := fieldDeliveryLink(t, now)
	l.client = client
	l.stableGrant = l.grant
	for _, a := range l.accounts {
		a.control = &mailPipe{}
		a.control.latencyAt.Store(now.Add(-time.Millisecond).UnixNano())
	}
	return l
}

func addSlowFetches(p *mailPipe, n int, now time.Time) {
	for i := n; i > 0; i-- {
		end := now.Add(-time.Duration(i) * 100 * time.Millisecond)
		p.readerHistory.observe(end.Add(-70*time.Millisecond), end)
	}
}

func TestInteractiveReaderHintEvidence(t *testing.T) {
	now := time.Now()
	l := readerLink(t, true, now)
	check := func(want string) {
		t.Helper()
		if got := string(l.readerHint(l.attached, now)); got != "\x01"+want {
			t.Fatalf("hint %q, want %q", got, want)
		}
	}
	addSlowFetches(l.accounts[3].control, 3, now)
	addSlowFetches(l.accounts[7].control, 3, now)
	addSlowFetches(l.accounts[2].control, 2, now)
	addSlowFetches(l.accounts[1].control, 3, now.Add(-2*time.Second))
	check("d,h")
	l.accounts[3].control = &mailPipe{}
	check("h")
	l.accounts[7].control.latencyAt.Store(now.Add(-3 * time.Second).UnixNano())
	check("")
	for _, a := range l.accounts {
		addSlowFetches(a.control, 3, now)
	}
	check("")
	l.mu.Lock()
	got := l.readerHint(l.attached, now)
	l.mu.Unlock()
	if got != nil {
		t.Fatal("busy link produced hint")
	}
}

func TestInteractiveReaderHintOrderAndExpiry(t *testing.T) {
	now := time.Now()
	l := readerLink(t, false, now)
	id := l.attached
	slices.Reverse(l.accounts)
	l.acceptReaderHint(id, 7, []byte("\x01d,h"), now)
	first := l.readerAdvice
	if first.reports != 1 || first.slow != ([20]bool{4: true, 0: true}) {
		t.Fatal(first)
	}
	for _, b := range []string{"", "\x02d,h", "\x01a,a", "\x01h,d", "\x01unknown", "\x01a,b,c,d,e", "\x01a,", "\x01,"} {
		l.acceptReaderHint(id, 8, []byte(b), now)
		if l.readerAdvice != first {
			t.Fatal("accepted", b)
		}
	}
	l.acceptReaderHint(SessionID{9}, 8, []byte{1}, now)
	l.acceptReaderHint(id, 6, []byte{1}, now)
	l.acceptReaderHint(id, 7, []byte{1}, now.Add(time.Second))
	if l.readerAdvice != first {
		t.Fatal("stale hint refreshed preference")
	}
	l.acceptReaderHint(id, 8, []byte{1}, now)
	if l.readerAdvice.reports != 2 || l.readerAdvice.slow != ([20]bool{}) {
		t.Fatal("recovery ignored")
	}
	l.acceptReaderHint(id, 9, []byte("\x01c,d"), now.Add(-readerHintTTL-time.Second))
	for seq := uint64(1); seq <= 32; seq++ {
		a, e := l.sendClassMode(t.Context(), header(sealed, id, seq), true, nil, false, false, false)
		if e != nil {
			t.Fatal(e)
		}
		<-a.interactive
		a.controlQueued--
		if a.delayedControlFallbacks.Load() != 0 {
			t.Fatal("stale fallback")
		}
	}
	for _, a := range l.accounts {
		if a.delayedControlSkips.Load() != 0 {
			t.Fatal("expired advice used")
		}
	}
	l.acceptReaderHint(id, 10, []byte("\x01a,b"), now)
	if err := l.unionGrant(id, l.grant); err != nil {
		t.Fatal(err)
	}
	l.acceptReaderHint(id, 11, []byte("\x01a,b"), now)
	if l.readerAdvice.slow != ([20]bool{}) {
		t.Fatal("advice survived grant change")
	}
}

// The fastest tagged writes have a slow receiving endpoint. Exercise real
// admission for both interactive packets and fresh receipt batches.
func TestInteractiveReaderHintReturnTraffic(t *testing.T) {
	for _, feedback := range []bool{false, true} {
		now := time.Now()
		l := readerLink(t, false, now)
		l.acceptReaderHint(l.attached, 2, []byte("\x01c,d"), now)
		send := func(seq uint64) *mailAccountState {
			l.feedbackAt = time.Time{}
			l.burst = controlTurn{}
			a, e := l.sendClassMode(t.Context(), header(sealed, l.attached, seq), true, nil, false, feedback, false)
			if e != nil {
				t.Fatal(e)
			}
			if feedback {
				<-a.feedbackQueue
			} else {
				<-a.interactive
			}
			a.controlQueued--
			return a
		}
		for seq := uint64(1); seq <= 64; seq++ {
			if a := send(seq); a == l.accounts[2] || a == l.accounts[3] {
				t.Fatal("used slow reader with healthy alternatives", feedback, seq)
			}
		}
		for i, a := range l.accounts {
			a.ready = i == 2
		}
		if send(65) != l.accounts[2] || l.accounts[2].delayedControlFallbacks.Load() != 1 {
			t.Fatal("reader hint blocked only path", feedback)
		}
	}
}

func TestPathProbeReaderHintNegotiation(t *testing.T) {
	key := make([]byte, 32)
	h, hello, err := initiate(key, "test")
	if err != nil {
		t.Fatal(err)
	}
	sc, ack, err := respond(key, "test", hello)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := h.finish(ack)
	if err != nil {
		t.Fatal(err)
	}
	pair := func(c *cipherPair, client bool) (*Session, *IMAPLink) {
		l := readerLink(t, client, time.Now())
		l.attached, l.peerSession, l.grantSession = c.id, c.id, c.id
		l.receivedRoutes = make(map[receivedRoute]string)
		for _, a := range l.accounts {
			a.id = c.id
		}
		c.sequence = 1
		return &Session{ctx: t.Context(), server: !client, link: l, cipher: c, pathProbes: make(map[uint64]pathProbePending), pathEcho: make(chan pathEchoRequest, 4)}, l
	}
	phone, pl := pair(cc, true)
	server, sl := pair(sc, false)
	addSlowFetches(pl.accounts[7].control, 3, time.Now())
	receive := func(from, to *IMAPLink, s *Session) frame {
		t.Helper()
		for _, a := range from.accounts {
			select {
			case w := <-a.interactive:
				plain, seq, err := s.cipher.open(w.body)
				if err != nil {
					t.Fatal(err)
				}
				f, err := decodeFrame(plain)
				if err != nil {
					t.Fatal(err)
				}
				s.handlePathProbe(f, seq)
				if len(s.pathEcho) != 0 || !s.server && s.readerHints.Load() {
					t.Fatal("unverified physical route accepted")
				}
				to.receivedRoutes[receivedRoute{s.cipher.id, seq}] = a.config.ID
				s.handlePathProbe(f, seq)
				s.handlePathProbe(f, seq)
				return f
			default:
			}
		}
		t.Fatal("missing packet")
		return frame{}
	}
	for i := 0; i < 2; i++ {
		if err := phone.StartPathProbe("", time.Now()); err != nil {
			t.Fatal(err)
		}
		f := receive(pl, sl, server)
		if len(server.pathEcho) != 1 {
			t.Fatal("missing or duplicate echo")
		}
		req := <-server.pathEcho
		if req.account != "" || req.mode != pathAdaptive || req.token != f.offset {
			t.Fatal("changed echo semantics")
		}
		if i == 0 {
			if len(f.data) != 0 || req.readerHints {
				t.Fatal("legacy peer received extension")
			}
			server.announceReaderHints(t.Context(), sl, req.token)
			server.announceReaderHints(t.Context(), sl, req.token)
			if sc.sequence != 2 {
				t.Fatal("duplicate announcement")
			}
			receive(sl, pl, phone)
			if !phone.readerHints.Load() || len(phone.pathProbes) != 1 {
				t.Fatal("capability counted as a reply")
			}
		} else if !req.readerHints || string(f.data) != "\x01h" || !sl.readerAdvice.slow[7] {
			t.Fatal("missing encrypted reader advice")
		}
	}

	addSlowFetches(sl.accounts[6].control, 3, time.Now())
	payload := append([]byte{1}, sl.readerHint(sc.id, time.Now())...)
	if string(payload) != "\x01\x01g" {
		t.Fatal("server hint")
	}
	f := frame{kind: frameAccountPong, stream: pathAdaptive, offset: 99, data: payload}
	pl.receivedRoutes[receivedRoute{cc.id, 9}] = "a"
	phone.handlePathProbe(f, 9)
	if pl.readerAdvice.token != 0 {
		t.Fatal("unsolicited pong")
	}
	f.offset = 2
	pl.receivedRoutes[receivedRoute{cc.id, 10}] = "a"
	phone.pathResults = make(chan PathProbeResult, 1)
	phone.handlePathProbe(f, 10)
	if !pl.readerAdvice.slow[6] || len(phone.pathResults) != 1 || (<-phone.pathResults).Scope != 1 {
		t.Fatal("missing reverse advice or reply")
	}
}

func TestInteractiveReaderHintCombination(t *testing.T) {
	allowed := [20]bool{true, true, true, true, true}
	readers := [20]bool{true, true}
	rounds := [20]bool{2: true}
	if got := combineReaderDelays(readers, rounds, allowed); got != ([20]bool{true, true, true}) {
		t.Fatal(got)
	}
	rounds[3] = true
	if got := combineReaderDelays(readers, rounds, allowed); got != readers {
		t.Fatal("concentrated on a single path")
	}
}

// RC15 phone slot 6 finished a 303 ms FETCH just before another
// adaptive request. A second stall on that return path cost 428 ms.
func TestInteractiveReaderSevereStall(t *testing.T) {
	now := time.Now()
	l := readerLink(t, true, now)
	hint := func(at time.Time, want string) {
		t.Helper()
		if got := string(l.readerHint(l.attached, at)); got != "\x01"+want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	stall := func(i int, elapsed time.Duration) {
		l.accounts[i].control.readerHistory.observe(now.Add(-elapsed), now)
	}
	stall(5, 303*time.Millisecond)
	stall(0, 199*time.Millisecond)
	hint(now.Add(450*time.Millisecond), "f")
	hint(now.Add(751*time.Millisecond), "")
	addSlowFetches(l.accounts[7].control, 3, now)
	for i := 0; i < 4; i++ {
		stall(i, 220*time.Millisecond)
	}
	// Simultaneous stalls cannot mask the existing repeated-delay hint.
	hint(now, "h")
	l.accounts[5].control = &mailPipe{}
	hint(now, "h")
}
