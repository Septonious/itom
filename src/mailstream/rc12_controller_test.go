package mailstream

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestRC12AuthenticatedControllerTransitions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 4)
	server, err := NewIMAPLink(ctx, "controller12", accounts, false)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := NewIMAPLink(ctx, "controller12", accounts, true)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ids := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	var desired, cap atomic.Int32
	desired.Store(2)
	connected := make(chan *Session, 1)
	key := bytes.Repeat([]byte{9}, 32)
	go ServeWithOptions(ctx, server, "controller12", key, func(context.Context, string, string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
		return a, nil
	}, ServerOptions{AdaptiveAccounts: true, AccountCeiling: func(n int) { cap.Store(int32(n)) }, InitialAccountGrant: func() []string { return ids[:2] }, LiveAccountGrant: func() []string { return ids[:desired.Load()] }, Connected: func(s *Session) { connected <- s }})
	s, err := ConnectAdaptive(ctx, client, "controller12", key, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var peer *Session
	select {
	case peer = <-connected:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if cap.Load() != 4 {
		t.Fatal("ceiling", cap.Load())
	}
	if err = s.SetActiveLimit(ctx, 1); err == nil {
		t.Fatal("one-account request accepted")
	}
	if _, err = server.knownGrant(ids[:1]); err == nil {
		t.Fatal("one-account grant accepted")
	}
	wait := func(n int) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			c, v := client.Snapshot(), server.Snapshot()
			if c.AllocatedAccounts == n && v.AllocatedAccounts == n && !c.GrantChanging && !v.GrantChanging && c.Ready == n && c.Data == n && c.Writers == n && c.ControlWriters == n && v.Data == n && v.Writers == n && v.ControlWriters == n {
				return
			}
			if time.Now().After(deadline) || ctx.Err() != nil {
				t.Fatalf("want %d: client grant/ready/data/writer/control=%d/%d/%d/%d/%d server=%d/%d/%d/%d/%d err=%v", n, c.AllocatedAccounts, c.Ready, c.Data, c.Writers, c.ControlWriters, v.AllocatedAccounts, v.Ready, v.Data, v.Writers, v.ControlWriters, s.Err())
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	wait(2)
	if err = s.ReportCapacity(CapacityReport{Demand: true, Progress: true, Healthy: true, Fresh: true, Ready: 2, Rate: 10000, Queue: 600000, Epoch: 1}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		r, ok := peer.PeerCapacity(time.Now())
		if ok && r.Sequence > 0 {
			if !r.Demand || r.Ready != 2 || r.Queue != 600000 || r.Epoch != 1 {
				t.Fatal(r)
			}
			if _, ok = peer.PeerCapacity(time.Now().Add(4 * time.Second)); ok {
				t.Fatal("expired report")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("capacity report not delivered")
		}
		time.Sleep(20 * time.Millisecond)
	}
	stream, err := s.OpenTCP(ctx, "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	stream.SetDeadline(time.Now().Add(70 * time.Second))
	transfer := func() {
		t.Helper()
		want := bytes.Repeat([]byte("controller-rc12!"), 16384)
		done := make(chan error, 1)
		go func() { _, e := stream.Write(want); done <- e }()
		got := make([]byte, len(want))
		if _, e := io.ReadFull(stream, got); e != nil || !bytes.Equal(got, want) {
			t.Fatalf("echo failed %v", e)
		}
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	transfer()
	for _, n := range []int32{4, 2, 4} {
		desired.Store(n)
		wait(int(n))
		transfer()
		if _, err = s.Ping(ctx); err != nil {
			t.Fatal(err)
		}
		t.Logf("verified grant %d, matching client and server data/writer roles, echo and probe", n)
	}
}
