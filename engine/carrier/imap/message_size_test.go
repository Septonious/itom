package imap

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// A loopback-only experiment for ordinary RFC 5322 messages. The artificial
// delay is applied after successful storage but before the APPEND reply;
// it does not simulate mailbox visibility or a physical network.
type sizeFixtureSession struct {
	imapserver.Session
	completionDelay time.Duration
}

func (s sizeFixtureSession) Append(folder string, r protocol.LiteralReader, options *protocol.AppendOptions) (*protocol.AppendData, error) {
	d, e := s.Session.Append(folder, r, options)
	if e == nil && s.completionDelay > 0 {
		time.Sleep(s.completionDelay)
	}
	return d, e
}

// Every body consists of complete 64-byte CRLF-terminated text lines.
// Header bytes are counted separately from the identical aggregate body.
func sizeExperimentMessage(body []byte, id int) []byte {
	header := fmt.Sprintf("From: fixture@example.test\r\nTo: fixture@example.test\r\nSubject: Message size experiment %08d\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=us-ascii\r\n\r\n", id)
	return append([]byte(header), body...)
}

type messageSizeSample struct {
	first, full            time.Duration
	appendTimes, readTimes []time.Duration
	literalBytes           int
}

func sizeMedian(xs []time.Duration) time.Duration {
	copyOf := append([]time.Duration(nil), xs...)
	sort.Slice(copyOf, func(i, j int) bool { return copyOf[i] < copyOf[j] })
	mid := len(copyOf) / 2
	if len(copyOf)%2 != 0 {
		return copyOf[mid]
	}
	return copyOf[mid-1] + (copyOf[mid]-copyOf[mid-1])/2
}

func sizeTrial(t *testing.T, writer, reader *Mailbox, body []byte, size, id int) messageSizeSample {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var sample messageSizeSample
	messages := make([][]byte, 0, len(body)/size)
	for i := 0; i < len(body); i += size {
		messages = append(messages, sizeExperimentMessage(body[i:i+size], id+i/size))
	}
	start := time.Now()
	for _, msg := range messages {
		sample.literalBytes += len(msg)
		begin := time.Now()
		ref, e := writer.Append(ctx, "INBOX", msg)
		if e != nil {
			t.Fatal(e)
		}
		sample.appendTimes = append(sample.appendTimes, time.Since(begin))
		begin = time.Now()
		got, e := reader.Read(ctx, ref)
		if e != nil || !bytes.Equal(got, msg) {
			t.Fatalf("message bytes not verified: %v", e)
		}
		sample.readTimes = append(sample.readTimes, time.Since(begin))
		if sample.first == 0 {
			sample.first = time.Since(start)
		}
	}
	sample.full = time.Since(start)
	if sample.first <= 0 || sample.full < sample.first || len(sample.appendTimes) != len(messages) || len(sample.readTimes) != len(messages) {
		t.Fatal("invalid timing evidence")
	}
	return sample
}

func TestMessageSizeDeliveryExperiment(t *testing.T) {
	if testing.Short() {
		t.Skip("timed loopback experiment")
	}
	const total = 64 << 10
	body := bytes.Repeat(append(bytes.Repeat([]byte("x"), 62), '\r', '\n'), total/64)
	sizes := []int{4 << 10, 16 << 10, 32 << 10, 64 << 10}
	for _, mode := range []struct {
		name    string
		delay   time.Duration
		repeats int
	}{{"memory", 0, 12}, {"completion-delay", 20 * time.Millisecond, 4}} {
		t.Run(mode.name, func(t *testing.T) {
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return sizeFixtureSession{s, mode.delay} })
			cfg.MaxMessageBytes = 128 << 10
			cfg.Timeout = 2 * time.Second
			writer, e := ConnectTLS(context.Background(), cfg, "test-user", "test-password")
			if e != nil {
				t.Fatal(e)
			}
			defer writer.Close()
			reader, e := ConnectTLS(context.Background(), cfg, "test-user", "test-password")
			if e != nil {
				t.Fatal(e)
			}
			defer reader.Close()
			// Establish both connection roles before recording. Warm each size once.
			id := 0
			for _, size := range sizes {
				sizeTrial(t, writer, reader, body, size, id)
				id += len(body) / size
			}
			samples := make(map[int][]messageSizeSample)
			// Balanced rotation across the four sizes; no concurrent operations and no
			// hidden warmup time in recorded trials. No assertion on noisy wall time.
			for round := 0; round < mode.repeats; round++ {
				for i := range sizes {
					size := sizes[(i+round)%len(sizes)]
					s := sizeTrial(t, writer, reader, body, size, id)
					id += len(body) / size
					samples[size] = append(samples[size], s)
					t.Logf("SIZE_SAMPLE mode=%s round=%d body=%d messages=%d literal=%d first_us=%d full_us=%d append_median_us=%d read_median_us=%d", mode.name, round, size, len(s.appendTimes), s.literalBytes, s.first.Microseconds(), s.full.Microseconds(), sizeMedian(s.appendTimes).Microseconds(), sizeMedian(s.readTimes).Microseconds())
				}
			}
			for _, size := range sizes {
				var first, full, appends, reads []time.Duration
				for _, s := range samples[size] {
					first = append(first, s.first)
					full = append(full, s.full)
					appends = append(appends, s.appendTimes...)
					reads = append(reads, s.readTimes...)
				}
				if len(full) != mode.repeats {
					t.Fatal("incomplete size cohort")
				}
				t.Logf("SIZE_SUMMARY mode=%s body=%d messages=%d repeats=%d literal=%d first_us=%d full_us=%d append_median_us=%d read_median_us=%d", mode.name, size, total/size, len(full), samples[size][0].literalBytes, sizeMedian(first).Microseconds(), sizeMedian(full).Microseconds(), sizeMedian(appends).Microseconds(), sizeMedian(reads).Microseconds())
			}
		})
	}
}
