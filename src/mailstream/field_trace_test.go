package mailstream

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFieldTraceGenerationAndBounds(t *testing.T) {
	l := &IMAPLink{}
	a := &mailAccountState{config: MailAccount{ID: "private-account"}, link: l}
	l.accounts = []*mailAccountState{a}
	s := &Session{link: l, cipher: &cipherPair{id: SessionID{1}}}
	if s.SampleFieldTrace() != nil || a.fieldCommand(nil, 1, time.Time{}).capture != nil {
		t.Fatal("capture active by default")
	}
	s.EnableFieldTrace()
	f := s.field.Load()
	p := &mailPipe{}
	p.path.ID = 14
	now := time.Now()
	for range cap(f.commands) + 1 {
		c := a.fieldAppend(p, false, time.Now(), now, 4096)
		c.row()
		c.finish(nil)
	}
	for range cap(f.probes) + 1 {
		f.probe(now, a.config.ID, FieldProbe{Kind: "received", Token: 7})
	}
	s.mu.Lock()
	w := s.SampleFieldTrace()
	s.mu.Unlock()
	if w == nil || w.Delivery != nil || w.Sequence != 1 || w.CommandDrops != 1 || w.ProbeDrops != 1 || len(w.Commands) != 512 || len(w.Probes) != 128 {
		t.Fatal("missing contention or bound")
	}
	v := w.Commands[0]
	if v[2] != 1 || v[3] != 4 || v[4] != 1 || v[5] != 4096 || v[7] != 14 || v[8] < 0 || w.Probes[0].Slot != 1 {
		t.Fatal("bad sample", v)
	}
	raw, err := json.Marshal(w)
	if err != nil || strings.Contains(string(raw), "private-account") {
		t.Fatal("raw identifier")
	}
	old := a.fieldCommand(p, 1, time.Time{})
	next := &Session{link: l, cipher: &cipherPair{id: SessionID{2}}}
	next.EnableFieldTrace()
	old.finish(nil)
	s.DisableFieldTrace()
	b := next.SampleFieldTrace()
	if b.Sequence != 1 || b.Pair == w.Pair || len(b.Commands) != 0 || b.Delivery == nil || l.field.Load() != next.field.Load() {
		t.Fatal("stale session or lost owner")
	}
	next.DisableFieldTrace()
	if l.field.Load() != nil || next.SampleFieldTrace() != nil {
		t.Fatal("trace still enabled")
	}
}

func TestFieldProbeRejections(t *testing.T) {
	id := SessionID{1}
	l := &IMAPLink{attached: id, peers: map[string]bool{"a": true}}
	a := &mailAccountState{config: MailAccount{ID: "a"}, id: id, ready: true, interactive: make(chan mailWork, 4), feedbackQueue: make(chan mailWork, 2), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
	l.accounts = []*mailAccountState{a}
	s := &Session{link: l, cipher: &cipherPair{id: id}, ctx: context.Background(), pathProbes: map[uint64]pathProbePending{}}
	s.EnableFieldTrace()
	defer s.DisableFieldTrace()
	now := time.Now()
	l.mu.Lock()
	_ = s.PathProbeAccounts(nil)
	if s.StartPathProbe("a", now) != ErrCapacity {
		t.Fatal("waited for lock")
	}
	l.mu.Unlock()
	s.pathProbes[7] = pathProbePending{"a", now}
	if s.StartPathProbe("a", now) != ErrCapacity {
		t.Fatal("duplicate")
	}
	s.ExpirePathProbes(now.Add(pathProbeTimeout))
	w := s.SampleFieldTrace()
	if len(w.Probes) != 4 || w.Probes[0].Reason != "link_busy" || w.Probes[1].Kind != "declined" || w.Probes[2].Reason != "outstanding" || w.Probes[3].Kind != "timeout" {
		t.Fatal(w.Probes)
	}
	check := func(want string) {
		var e FieldProbe
		err := l.admitPinnedProbe(s.ctx, id, "a", header(sealed, id, 4), &e)
		if err != ErrCapacity || e.Reason != want {
			t.Fatal(want, e, err)
		}
	}
	a.feedbackQueue <- mailWork{}
	check("feedback")
	<-a.feedbackQueue
	a.interactive <- mailWork{}
	check("interactive")
	<-a.interactive
	a.controlWriter.interactiveTags <- struct{}{}
	check("reserved_tag")
}

func TestFieldTracePairedMailEcho(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	newLink := func(client bool) *IMAPLink {
		l, err := NewStoredIMAPLink(ctx, "application", accounts, client, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	server, phone := newLink(false), newLink(true)
	defer server.Close()
	defer phone.Close()
	key := make([]byte, 32)
	connected := make(chan *Session, 1)
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, server, "application", key, func(call context.Context, network, target string) (net.Conn, error) {
			if target != pathProbeTarget {
				return nil, ErrProtocol
			}
			return fixturePathEcho(call, 1), nil
		}, func(peer *Session) { peer.EnableFieldTrace(); connected <- peer })
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("server did not stop")
		}
	}()
	c, err := Connect(ctx, phone, "application", key)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.EnableFieldTrace()
	defer c.DisableFieldTrace()
	var peer *Session
	select {
	case peer = <-connected:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	defer peer.DisableFieldTrace()
	fixtureMailPathRTT(t, ctx, c, "")
	fixtureMailPathRTT(t, ctx, c, accounts[0].ID)
	stages := map[uint64]map[string]bool{}
	for _, s := range []*Session{c, peer} {
		w := s.SampleFieldTrace()
		if w.Pair != c.field.Load().pair || w.CommandDrops+w.ProbeDrops != 0 || len(w.Commands) == 0 {
			t.Fatal("incomplete pair")
		}
		for _, e := range w.Probes {
			if e.Token == 0 {
				continue
			}
			if stages[e.Token] == nil {
				stages[e.Token] = map[string]bool{}
			}
			stages[e.Token][e.Kind] = true
		}
	}
	n := 0
	for _, stage := range stages {
		if !stage["admitted"] {
			continue
		}
		for _, k := range []string{"received", "challenge", "reply", "queued", "returned"} {
			if !stage[k] {
				t.Fatalf("missing %s: %v", k, stage)
			}
		}
		n++
	}
	if n != 2 {
		t.Fatal(stages)
	}
}

func TestFieldGrantPeakSurvivesRollback(t *testing.T) {
	id := SessionID{2}
	l := &IMAPLink{attached: id, grantSession: id, grant: map[string]bool{"a": true, "b": true}}
	l.stableGrant = l.grant
	l.accountCeiling.Store(8)
	s := &Session{link: l, cipher: &cipherPair{id: id}}
	s.EnableFieldTrace()
	defer s.DisableFieldTrace()
	if err := l.unionGrant(id, map[string]bool{"b": true, "c": true}); err != nil {
		t.Fatal(err)
	}
	l.commitGrant(id, l.stableGrant)
	if g := s.SampleFieldTrace().Grant; g == nil || *g != (FieldGrant{8, 2, 2, 3}) {
		t.Fatal(g)
	}
	l.mu.Lock()
	w := s.SampleFieldTrace()
	l.mu.Unlock()
	if w.Grant != nil {
		t.Fatal("contended grant reported")
	}
}

func TestPathProbeAccountSnapshot(t *testing.T) {
	id := SessionID{1}
	granted := map[string]bool{"a": true, "b": true}
	l := &IMAPLink{attached: id, grantSession: id, peerSession: id,
		grant: granted, peers: granted, stableGrant: granted}
	l.adaptiveAccounts.Store(true)
	for _, name := range []string{"a", "b"} {
		l.accounts = append(l.accounts, &mailAccountState{config: MailAccount{ID: name},
			id: id, ready: true, controlWriter: &mailPipe{}})
	}
	s := &Session{link: l, cipher: &cipherPair{id: id}}
	var storage [20]string
	check := func(complete bool, want ...string) {
		t.Helper()
		got, ok := s.PathProbeAccountSnapshot(storage[:0])
		if ok != complete || !slices.Equal(got, want) {
			t.Fatalf("snapshot %v complete=%t, want %v complete=%t", got, ok, want, complete)
		}
	}
	// Contention must be visible to the scheduler even with tracing disabled.
	for _, trace := range []bool{false, true} {
		if trace {
			s.EnableFieldTrace()
			defer s.DisableFieldTrace()
		}
		check(true, "a", "b")
		l.mu.Lock()
		check(false)
		l.mu.Unlock()
		l.accounts[0].mu.Lock()
		check(false, "b")
		l.accounts[1].mu.Lock()
		check(false)
		l.grantChanging = true
		check(true)
		l.grantChanging = false
		l.accounts[1].mu.Unlock()
		l.accounts[0].mu.Unlock()
	}
	p := s.SampleFieldTrace().Probes
	if len(p) != 5 || p[1].Reason != "link_busy" || p[2].Busy != 1 || p[2].Eligible != 2 || p[3].Busy != 3 {
		t.Fatalf("unexpected sweep evidence %+v", p)
	}
}
