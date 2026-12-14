package mobile

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Simulate ten lost pairs in a burst of 35 distinct uncached lookups.
// This is one possible explanation for RC5's counts, not a packet capture.
func TestDirectBurstSurvivesFirstDatagramLoss(t *testing.T) {
	var attempts sync.Map
	var sends, dials atomic.Int32
	primary := udpResolver(t, func(q []byte) []byte {
		sends.Add(1)
		// Use the entire question, independent of the randomized query ID.
		if _, seen := attempts.LoadOrStore(string(q[12:]), true); !seen && q[13] == 'x' {
			return nil
		}
		return dnsReply(t, q)
	})
	backup := udpResolver(t, func(q []byte) []byte { return nil })
	r, err := newDNSResolver(defaultDNSSettings(), func(ctx context.Context, n, a string) (net.Conn, error) {
		dials.Add(1)
		dest := primary
		if a == net.JoinHostPort(backupDNS, "53") {
			dest = backup
		}
		if n != "udp" {
			t.Errorf("unexpected network %s", n)
		}
		return (&net.Dialer{}).DialContext(ctx, n, dest)
	}, forbiddenTunnel(t))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var lost atomic.Int32
	for i := range 35 {
		wg.Go(func() {
			prefix := "a"
			if i < 10 {
				prefix = "x"
			}
			q, _ := dnsQuestion(prefix + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".test")
			binary.BigEndian.PutUint16(q, uint16(i+1))
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			reply, err := r.exchange(ctx, q)
			if err != nil || !validDNSReply(q, reply) {
				lost.Add(1)
			}
		})
	}
	wg.Wait()
	if r.directRetries.Load() != 10 || (&Client{resolver: r}).trafficSnapshot().DNSLookupFailures != 0 || lost.Load() != 0 || dials.Load() != 70 || sends.Load() != 45 || r.fallbackActive.Load() != 0 {
		t.Fatalf("lost=%d sockets=%d primary_datagrams=%d", lost.Load(), dials.Load(), sends.Load())
	}
}
