package imap

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"
)

// fixtureText reconstructs a message locally at each endpoint so that the
// reader depends only on the operation ID and the declared body size.
func fixtureText(id, bodyBytes int) []byte {
    line := append(bytes.Repeat([]byte{byte('a' + id%26)}, 62), '\r', '\n')
    return sizeExperimentMessage(bytes.Repeat(line, bodyBytes/64), id)
}

// TestLoopbackConcurrentMailboxEvidence exercises only ordinary synthetic
// text messages against the in-process TLS fixture. References are passed by
// the test harness, not a production protocol. No external provider, packet
// forwarding, artificial network model, or application RTT is involved.
func TestLoopbackConcurrentMailboxEvidence(t *testing.T) {
	if testing.Short() {
		t.Skip("timed local mailbox fixture")
	}
	const (
		perPair = 8
		bodyBytes = 16 << 10
	)
	for _, pairs := range []int{1, 4, 8} {
		t.Run(fmt.Sprintf("pairs-%d", pairs), func(t *testing.T) {
			cfg, sessions := tlsFixture(t)
			cfg.MaxMessageBytes = 64 << 10
			cfg.Timeout = 3 * time.Second
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			type pair struct{ writer, reader *Mailbox }
			clients := make([]pair, pairs)
			defer func() {
				for _, c := range clients {
					if c.writer != nil {
						c.writer.Close()
					}
					if c.reader != nil {
						c.reader.Close()
					}
				}
			}()
			for i := range clients {
				var err error
				clients[i].writer, err = ConnectTLS(ctx, cfg, "test-user", "test-password")
				if err != nil {
					t.Fatal(err)
				}
				clients[i].reader, err = ConnectTLS(ctx, cfg, "test-user", "test-password")
				if err != nil {
					t.Fatal(err)
				}
			}
			type record struct {
				id int
				ref Reference
				started, appended time.Time
			}
			type result struct {
				record
				readStarted, verified time.Time
				literal int
			}
			results := make(chan result, pairs*perPair)
			errs := make(chan error, 2*pairs)
			fail := func(err error) {
				errs <- err
				cancel()
			}
			startGate := make(chan struct{})
			var wg sync.WaitGroup
			for i, c := range clients {
				jobs := make(chan record, 1)
				wg.Add(2)
				go func(i int, writer *Mailbox) {
					defer wg.Done()
					defer close(jobs)
					<-startGate
					for j := 0; j < perPair; j++ {
						id := i*perPair+j
						msg := fixtureText(id, bodyBytes)
						started := time.Now()
						ref, err := writer.Append(ctx, "INBOX", msg)
						if err != nil {
							fail(fmt.Errorf("writer %d message %d: %w", i, id, err))
							return
						}
						r := record{id, ref, started, time.Now()}
						select {
						case jobs <- r:
						case <-ctx.Done():
							fail(ctx.Err())
							return
						}
					}
				}(i, c.writer)
				go func(reader *Mailbox) {
					defer wg.Done()
					<-startGate
					for r := range jobs {
						readStarted := time.Now()
						got, err := reader.Read(ctx, r.ref)
						verified := time.Now()
						if err != nil {
							fail(fmt.Errorf("reader message %d: %w", r.id, err))
							return
						}
						if !bytes.Equal(got, fixtureText(r.id, bodyBytes)) {
							fail(fmt.Errorf("reader message %d: content mismatch", r.id))
							return
						}
						results <- result{r, readStarted, verified, len(got)}
					}
				}(c.reader)
			}
			start := time.Now()
			close(startGate)
			wg.Wait()
			elapsed := time.Since(start)
			close(results)
			close(errs)
			for err := range errs {
				t.Error(err)
			}
			if t.Failed() {
				t.Fatal("incomplete mailbox evidence")
			}
			seenIDs := make(map[int]bool)
			seenRefs := make(map[Reference]bool)
			var delivery []time.Duration
			var useful, literals int
			for v := range results {
				if v.id < 0 || v.id >= pairs*perPair || seenIDs[v.id] || seenRefs[v.ref] {
					t.Fatal("duplicate or unexpected receiver result", v.id, v.ref)
				}
				if v.started.Before(start) || v.appended.Before(v.started) || v.readStarted.Before(v.appended) || v.verified.Before(v.readStarted) {
					t.Fatal("inconsistent monotonic evidence", v.id)
				}
				seenIDs[v.id], seenRefs[v.ref] = true, true
				useful += bodyBytes
				literals += v.literal
				d := v.verified.Sub(v.started)
				delivery = append(delivery, d)
				t.Logf("LOCAL_MAILBOX_SAMPLE pairs=%d id=%d literal=%d append_us=%d fetch_us=%d verified_us=%d", pairs, v.id, v.literal, v.appended.Sub(v.started).Microseconds(), v.verified.Sub(v.readStarted).Microseconds(), d.Microseconds())
			}
			if len(seenIDs) != pairs*perPair || useful != pairs*perPair*bodyBytes || sessions.Load() != int32(2*pairs) || elapsed <= 0 {
				t.Fatalf("incomplete fixture: verified=%d bytes=%d sessions=%d elapsed=%s", len(seenIDs), useful, sessions.Load(), elapsed)
			}
			sort.Slice(delivery, func(i, j int) bool { return delivery[i] < delivery[j] })
			p95 := delivery[(95*len(delivery)+99)/100-1]
			p99 := delivery[(99*len(delivery)+99)/100-1]
			t.Logf("LOCAL_MAILBOX_SUMMARY pairs=%d expected=%d verified=%d useful=%d literals=%d elapsed_us=%d verified_body_mbps=%.3f min_us=%d median_us=%d p95_us=%d p99_us=%d max_us=%d", pairs, pairs*perPair, len(seenIDs), useful, literals, elapsed.Microseconds(), 8*float64(useful)/elapsed.Seconds()/1e6, delivery[0].Microseconds(), sizeMedian(delivery).Microseconds(), p95.Microseconds(), p99.Microseconds(), delivery[len(delivery)-1].Microseconds())
		})
	}
}
