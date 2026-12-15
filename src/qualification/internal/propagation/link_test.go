package propagation

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

// A per-Read delay would turn 16 records into 16 round trips. TLS setup and
// every application on the relay must instead see the same propagation.
func TestPropagationPipeline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const rtt = 21 * time.Millisecond
		a, b := net.Pipe()
		defer a.Close()
		l := &Link{Schedule: func(_ int, _ bool) time.Time { return time.Now().Add(rtt / 2) }}
		c := shape(t.Context(), b, l)
		defer c.Close()
		payload := bytes.Repeat([]byte("abcd"), 64<<10)
		got := make([]byte, len(payload))
		start := time.Now()
		go a.Write(payload)
		if _, err := io.ReadFull(c, got); err != nil || !bytes.Equal(got, payload) || time.Since(start) != rtt/2 {
			t.Fatalf("inbound %s, %v", time.Since(start), err)
		}
		if _, err := c.Write(got); err != nil {
			t.Fatal(err)
		}
		clear(got)
		if _, err := io.ReadFull(a, got); err != nil || !bytes.Equal(got, payload) || time.Since(start) != rtt {
			t.Fatalf("round trip %s, %v", time.Since(start), err)
		}
		synctest.Wait()
		if l.Bytes.Load() != 2*uint64(len(payload)) || l.queued.Load() != 0 {
			t.Fatal("unbalanced byte counts")
		}
	})
}

func TestPropagationCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := net.Pipe()
		defer a.Close()
		ctx, cancel := context.WithCancel(t.Context())
		l := &Link{Schedule: func(_ int, _ bool) time.Time { return time.Now().Add(time.Second) }}
		c := shape(ctx, b, l)
		start := time.Now()
		done := make(chan error, 1)
		go func() { _, err := c.Write(make([]byte, 1<<20)); done <- err }()
		synctest.Wait()
		cancel()
		c.Close()
		if err := <-done; err == nil || time.Since(start) != 0 {
			t.Fatal("blocked write outlived cancelled replay", err, time.Since(start))
		}
	})
}
