package mailstream

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestPathEchoRotateDrainsIssuedChallenges(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	local, peer := net.Pipe()
	defer local.Close()
	defer peer.Close()
	deadline, _ := ctx.Deadline()
	peer.SetDeadline(deadline)
	local.SetReadDeadline(deadline)
	next := make(chan pathEchoRequest, 1)
	pending := make(chan pathEchoRequest, 2)
	rotate := make(chan time.Time, 1)
	done := make(chan error, 1)
	first := pathEchoRequest{mode: pathAdaptive, token: 21, received: time.Now()}
	go func() { done <- writePathChallenges(ctx, local, first, next, pending, rotate) }()
	// Hold the first write across the soft cutoff with another request queued.
	select {
	case <-pending:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	rotate <- time.Now()
	next <- pathEchoRequest{mode: pathPinned, token: 22, received: time.Now()}
	var reply [17]byte
	reply[0] = 2
	if _, e := io.ReadFull(peer, reply[1:]); e != nil {
		t.Fatal(e)
	}
	if binary.BigEndian.Uint64(reply[1:]) != 21 {
		t.Fatal("wrong challenge")
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if len(next) != 1 || len(pending) != 0 {
		t.Fatal("lost request on generation boundary")
	}
	go func() { _, e := peer.Write(reply[:]); done <- e }()
	var got [17]byte
	if _, e := io.ReadFull(local, got[:]); e != nil || got != reply {
		t.Fatal("reply lost on rotation", e)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
func TestPathEchoBrokenStreamAborts(t *testing.T) {
	local, peer := net.Pipe()
	defer local.Close()
	peer.Close()
	if e := writePathChallenges(t.Context(), local, pathEchoRequest{token: 1, received: time.Now()}, nil, make(chan pathEchoRequest, 1), nil); e == nil {
		t.Fatal("closed connection treated as graceful expiry")
	}
}
