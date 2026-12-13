package imap

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/qualification"
)

// One synchronous writer and one independent reader per isolated TLS store.
// Seven messages each leaves room for text headers within 4 MiB even if
// every reader falls behind. This is a finite burst, without a flight owner.
func TestDiscoveryWriterOccupancy(t *testing.T) {
	if testing.Short() {
		t.Skip("timed loopback study")
	}
	const stores, perStore, size = 8, 7, 64 << 10
	type sample struct {
		written, read       Reference
		sent, tag, verified time.Time
		searches            int
	}
	for _, ms := range []time.Duration{0, 20, 40, 73, 107} {
		hold := ms * time.Millisecond
		t.Run(hold.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			var data [stores][perStore]sample
			var workers sync.WaitGroup
			gate := make(chan struct{})
			var literal int
			for i := range data {
				cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return publicationDelay{s, 0, hold} })
				cfg.MaxMessageBytes = 128 << 10
				cfg.Timeout = 4 * time.Second
				writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
				slot := fixtureSlot(t, reader)
				var text [perStore][]byte
				for j := range text {
					text[j] = fixtureText(i*perStore+j, size)
					literal += len(text[j])
				}
				workers.Go(func() {
					<-gate
					for j, body := range text {
						s := &data[i][j]
						s.sent = time.Now()
						ref, err := writer.Append(ctx, slot.Folder, body)
						s.tag = time.Now()
						if err != nil {
							cancel()
							t.Errorf("writer %d/%d: %v", i, j, err)
							return
						}
						s.written = ref
					}
				})
				workers.Go(func() {
					<-gate
					var previous protocol.UID
					for j, want := range text {
						ref, body, queries, err := discoverText(ctx, reader, slot, previous)
						if err != nil || !bytes.Equal(body, want) || ref.UID <= previous {
							cancel()
							t.Errorf("reader %d/%d: %v", i, j, err)
							return
						}
						s := &data[i][j]
						s.verified = time.Now()
						s.read, s.searches = ref, queries
						previous = ref.UID
					}
				})
			}
			start := time.Now()
			close(gate)
			workers.Wait()
			if literal > 4<<20 || t.Failed() {
				t.Fatal("invalid burst")
			}
			var verified, complete time.Duration
			var queries, early, peak int
			var commands, receipts []time.Duration
			for i, series := range data {
				for j, s := range series {
					if s.written != s.read || s.verified.Before(s.sent) {
						t.Fatal("inconsistent observation")
					}
					// Each new APPEND is a possible peak in occupied owners.
					concurrent := 0
					for _, other := range data {
						for _, o := range other {
							if !o.sent.After(s.sent) && o.tag.After(s.sent) {
								concurrent++
							}
						}
					}
					peak = max(peak, concurrent)
					verified = max(verified, s.verified.Sub(start))
					complete = max(complete, verified, s.tag.Sub(start))
					if s.verified.Before(s.tag) {
						early++
					}
					queries += s.searches
					commands = append(commands, s.tag.Sub(s.sent))
					receipts = append(receipts, s.verified.Sub(s.sent))
					t.Logf("BURST hold=%v store=%d index=%d sent_ns=%d tag_ns=%d verified_ns=%d queries=%d", hold, i, j, s.sent.Sub(start), s.tag.Sub(start), s.verified.Sub(start), s.searches)
				}
			}
			if peak < 1 || peak > stores {
				t.Fatal("invalid concurrency", peak)
			}
			const bits = stores * perStore * size * 8
			t.Logf("CAPACITY hold=%v attempts=%d lost=0 peak=%d searches=%d before_tag=%d literal=%d verified_Mbps=%.3f complete_Mbps=%.3f", hold, len(commands), peak, queries, early, literal, bits/verified.Seconds()/1e6, bits/complete.Seconds()/1e6)
			for i, times := range [][]time.Duration{commands, receipts} {
				dist, err := qualification.RTT(times)
				if err != nil || dist.Count != stores*perStore {
					t.Fatal("missing samples", err)
				}
				t.Logf("BURST_TIMES hold=%v phase=%s distribution=%+v", hold, []string{"append", "verified"}[i], dist)
			}
		})
	}
}
