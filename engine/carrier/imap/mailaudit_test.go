package imap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/qualification"
)

// Collect a finite, predeclared ordinary mail corpus on the local TLS fixture.
// This does not send forwarded traffic or execute a historical transport.
func TestLoopbackMailAudit(t *testing.T) {
	for _, name := range []string{"complete", "ambiguous", "stopped"} {
		uncertain := name == "ambiguous"
		stopped := name == "stopped"
		t.Run(name, func(t *testing.T) {
			var count atomic.Int32
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
				return appendFault{s, &count, func() bool { return uncertain && count.Load() == 4 }}
			})
			cfg.Timeout = 2 * time.Second
			cfg.MaxMessageBytes = 128 << 10
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			writer, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close()
			reader, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			a := qualification.MailAudit{Manifest: qualification.MailManifest{Fixture: "loopback-mail-v1"}}
			bodies := []int{1, 32, 128, 256}
			messages := make([][]byte, len(bodies))
			// Plan all complete message hashes before taking any measurements.
			for i, n := range bodies {
				line := []byte("Ordinary local mailbox fixture: a sample line of text.\r\n")
				messages[i] = sizeExperimentMessage(bytes.Repeat(line, n), i+100)
				a.Manifest.Messages = append(a.Manifest.Messages, qualification.MailSpec{ID: uint32(i + 1), Bytes: uint64(len(messages[i])), SHA256: qualification.MailDigest(messages[i])})
			}
			a.ManifestSHA256, err = a.Manifest.Digest()
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			for i, msg := range messages {
				id := uint32(i + 1)
				if stopped && i >= 2 {
					a.Source = append(a.Source, qualification.MailSourceReceipt{ID: id, Outcome: qualification.AppendNotAttempted})
					a.Sink = append(a.Sink, qualification.MailSinkReceipt{ID: id, Outcome: qualification.ReadNotAttempted})
					continue
				}
				s := qualification.MailSourceReceipt{ID: id, Bytes: uint64(len(msg)), SHA256: qualification.MailDigest(msg), Started: time.Since(start)}
				ref, err := writer.Append(ctx, "INBOX", msg)
				s.Finished = time.Since(start)
				d := qualification.MailSinkReceipt{ID: id}
				if err != nil {
					s.Outcome = qualification.AppendFailed
					if errors.Is(err, ErrAppendUncertain) {
						s.Outcome = qualification.AppendUncertain
					}
					d.Outcome = qualification.ReadNotAttempted
					if !uncertain || i != len(messages)-1 || s.Outcome != qualification.AppendUncertain {
						t.Fatal(err)
					}
				} else {
					s.Outcome = qualification.AppendConfirmed
					s.Ref = qualification.MailIdentity{Mailbox: ref.Mailbox, Validity: ref.Validity, UID: uint32(ref.UID)}
					if stopped && i == 1 {
						// Deliberate stop immediately after a confirmed ordinary mail write.
						cancel()
						d.Outcome = qualification.ReadNotAttempted
						a.Source = append(a.Source, s)
						a.Sink = append(a.Sink, d)
						continue
					}
					d.Ref = s.Ref
					d.Started = time.Since(start)
					got, err := reader.Read(ctx, ref)
					d.Finished = time.Since(start)
					if err != nil {
						d.Outcome = qualification.ReadFailed
						t.Fatal(err)
					}
					d.Outcome = qualification.ReadCompleted
					d.Bytes = uint64(len(got))
					d.SHA256 = qualification.MailDigest(got)
				}
				a.Source = append(a.Source, s)
				a.Sink = append(a.Sink, d)
			}
			a.Duration = time.Since(start)
			r, err := qualification.InspectMailAudit(a)
			if err != nil {
				t.Fatal(err)
			}
			if uncertain {
				if r.Complete || r.Uncertain != 1 || r.Verified != 3 || r.VerifiedLatency.Count != 3 {
					t.Fatal(r)
				}
			} else if stopped {
				if r.Complete || r.Confirmed != 2 || r.Verified != 1 || r.SkippedAppends != 2 || r.SkippedReads != 1 {
					t.Fatal(r)
				}
			} else if !r.Complete || r.Verified != 4 {
				t.Fatal(r)
			}
			expectedStores := int32(4)
			if stopped {
				expectedStores = 2
			}
			if count.Load() != expectedStores {
				t.Fatalf("unexpected storage operation count %d", count.Load())
			}
			raw, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("MAIL_AUDIT %s %s", name, raw)
			t.Logf("MAIL_AUDIT_RESULT %s verified=%d planned=%d verified_bytes=%d planned_bytes=%d uncertain=%d complete=%t", name, r.Verified, r.Planned, r.VerifiedBytes, r.PlannedBytes, r.Uncertain, r.Complete)
		})
	}
}
