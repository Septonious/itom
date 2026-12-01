package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

// This tests the actual TCP propagation adapter used by the encrypted fixture.
// It does not assume noisy loaded end-to-end RTT ranks monotonically.
func TestInterVPSPropagationEnforcesMeasuredRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	origin, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	go func() {
		for {
			c, e := origin.Accept()
			if e != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	const rtt = 20 * time.Millisecond
	go relayPropagation(ctx, proxy, origin.Addr().String(), rtt/2)
	for _, addr := range []string{origin.Addr().String(), proxy.Addr().String()} {
		c, e := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(time.Second))
		for i := 0; i < 3; i++ {
			start := time.Now()
			if _, e = c.Write([]byte{byte(i)}); e != nil {
				c.Close()
				t.Fatal(e)
			}
			b := make([]byte, 1)
			if _, e = io.ReadFull(c, b); e != nil || b[0] != byte(i) {
				c.Close()
				t.Fatal("echo", e, b)
			}
			elapsed := time.Since(start)
			t.Logf("%s round trip: %s", addr, elapsed)
			if addr == proxy.Addr().String() && elapsed < rtt {
				c.Close()
				t.Fatalf("encrypted hop bypassed: %s < %s", elapsed, rtt)
			}
		}
		c.Close()
	}
}
