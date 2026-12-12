package qualification

import (
	"testing"
	"time"
)

func validMailAudit(t *testing.T) MailAudit {
	t.Helper()
	a := MailAudit{Manifest: MailManifest{Fixture: "loopback-mail-v1"}, Duration: time.Second}
	for i := uint32(1); i <= 3; i++ {
		h := MailDigest([]byte{byte(i)})
		a.Manifest.Messages = append(a.Manifest.Messages, MailSpec{ID: i, Bytes: 1, SHA256: h})
		ref := MailIdentity{"INBOX", 1, i}
		start := time.Duration(i-1) * 10 * time.Millisecond
		a.Source = append(a.Source, MailSourceReceipt{i, 1, h, start, start + time.Millisecond, AppendConfirmed, ref})
		a.Sink = append(a.Sink, MailSinkReceipt{i, 1, h, start + time.Millisecond, start + 2*time.Millisecond, ReadCompleted, ref})
	}
	var err error
	a.ManifestSHA256, err = a.Manifest.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func TestMailAuditExactDelivery(t *testing.T) {
	a := validMailAudit(t)
	// Independent collection order does not change the report.
	a.Sink[0], a.Sink[2] = a.Sink[2], a.Sink[0]
	r, err := InspectMailAudit(a)
	if err != nil || !r.Complete || r.Verified != 3 || r.VerifiedBytes != 3 || r.AppendLatency.Count != 3 || r.ReadLatency.Median != time.Millisecond || r.VerifiedLatency.Median != 2*time.Millisecond {
		t.Fatal(r, err)
	}
}
func TestMailAuditRetainsObservedFailures(t *testing.T) {
	a := validMailAudit(t)
	a.Source[0].Outcome = AppendUncertain
	a.Source[0].Ref = MailIdentity{}
	a.Sink[0] = MailSinkReceipt{ID: 1, Outcome: ReadNotAttempted}
	a.Sink[1].Outcome = ReadFailed
	a.Sink[1].Bytes = 0
	a.Sink[1].SHA256 = ""
	a.Sink[2].SHA256 = MailDigest([]byte("different"))
	r, err := InspectMailAudit(a)
	if err != nil || r.Complete || r.Uncertain != 1 || r.ReadFailures != 1 || r.IntegrityFailures != 1 || r.Verified != 0 || r.VerifiedLatency.Count != 0 || r.AppendLatency.Count != 2 {
		t.Fatal(r, err)
	}
}
func TestMailAuditRejectsTampering(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*MailAudit)
	}{
		{"manifest changed", func(a *MailAudit) { a.Manifest.Messages[0].Bytes++ }},
		{"missing source", func(a *MailAudit) { a.Source = a.Source[:2] }},
		{"duplicate sink", func(a *MailAudit) { a.Sink[2] = a.Sink[0] }},
		{"unknown ID", func(a *MailAudit) { a.Sink[0].ID = 99 }},
		{"source digest", func(a *MailAudit) { a.Source[0].SHA256 = MailDigest([]byte("other")) }},
		{"wrong generation", func(a *MailAudit) { a.Sink[0].Ref.Validity++ }},
		{"reused identity", func(a *MailAudit) { a.Source[1].Ref = a.Source[0].Ref; a.Sink[1].Ref = a.Source[0].Ref }},
		{"early read", func(a *MailAudit) { a.Sink[0].Started = 0 }},
		{"overlapping sequential receipt", func(a *MailAudit) { a.Source[1].Started = 0 }},
		{"over deadline", func(a *MailAudit) { a.Sink[2].Finished = a.Duration + 1 }},
		{"missing outcome", func(a *MailAudit) { a.Sink[0].Outcome = "" }},
		{"failed read claiming payload", func(a *MailAudit) { a.Sink[0].Outcome = ReadFailed }},
		{"ambiguous append claiming read", func(a *MailAudit) { a.Source[0].Outcome = AppendUncertain; a.Source[0].Ref = MailIdentity{} }},
		{"noncanonical sink hash", func(a *MailAudit) { a.Sink[0].SHA256 = "invalid" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := validMailAudit(t)
			tc.edit(&a)
			if _, err := InspectMailAudit(a); err == nil {
				t.Fatal("malformed record accepted")
			}
		})
	}
}
func TestMailManifestRejectsBadSpecs(t *testing.T) {
	a := validMailAudit(t)
	for _, edit := range []func(*MailManifest){func(m *MailManifest) { m.Fixture = "remote" }, func(m *MailManifest) { m.Messages[0].ID = 0 }, func(m *MailManifest) { m.Messages[0].ID = m.Messages[1].ID }, func(m *MailManifest) { m.Messages[0].Bytes = 0 }, func(m *MailManifest) { m.Messages[0].Bytes = mailLiteralLimit + 1 }, func(m *MailManifest) { m.Messages[0].SHA256 = "" }} {
		m := a.Manifest
		m.Messages = append([]MailSpec(nil), m.Messages...)
		edit(&m)
		if _, err := m.Digest(); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
}

func TestMailAuditStoppedAfterConfirmedAppend(t *testing.T) {
	a := validMailAudit(t)
	a.Sink[1] = MailSinkReceipt{ID: 2, Outcome: ReadNotAttempted}
	a.Source[2] = MailSourceReceipt{ID: 3, Outcome: AppendNotAttempted}
	a.Sink[2] = MailSinkReceipt{ID: 3, Outcome: ReadNotAttempted}
	r, err := InspectMailAudit(a)
	if err != nil || r.Complete || r.Confirmed != 2 || r.Verified != 1 || r.SkippedReads != 1 || r.SkippedAppends != 1 || r.PlannedBytes != 3 || r.VerifiedBytes != 1 || r.AppendLatency.Count != 2 || r.VerifiedLatency.Count != 1 {
		t.Fatal(r, err)
	}
}
func TestMailAuditSkippedCannotInventEvidence(t *testing.T) {
	for _, edit := range []func(*MailAudit){
		func(a *MailAudit) {
			a.Source[1] = MailSourceReceipt{ID: 2, Outcome: AppendNotAttempted}
			a.Sink[1] = MailSinkReceipt{ID: 2, Outcome: ReadNotAttempted}
		}, // later attempted APPEND after stop
		func(a *MailAudit) {
			a.Source[2].Outcome = AppendNotAttempted
			a.Sink[2] = MailSinkReceipt{ID: 3, Outcome: ReadNotAttempted}
		}, // fabricated attempted data
		func(a *MailAudit) { a.Sink[2].Outcome = ReadNotAttempted }, // still claiming read data
	} {
		a := validMailAudit(t)
		edit(&a)
		if _, err := InspectMailAudit(a); err == nil {
			t.Fatal("invalid skipped receipt accepted")
		}
	}
}

func TestMailAuditEveryByteHasOneOutcome(t *testing.T) {
	edits := []struct {
		name  string
		edit  func(*MailAudit)
		bytes func(MailAuditReport) uint64
	}{
		{"uncertain", func(a *MailAudit) {
			a.Source[2].Outcome = AppendUncertain
			a.Source[2].Ref = MailIdentity{}
			a.Sink[2] = MailSinkReceipt{ID: 3, Outcome: ReadNotAttempted}
		}, func(r MailAuditReport) uint64 { return r.UncertainBytes }},
		{"append failed", func(a *MailAudit) {
			a.Source[2].Outcome = AppendFailed
			a.Source[2].Ref = MailIdentity{}
			a.Sink[2] = MailSinkReceipt{ID: 3, Outcome: ReadNotAttempted}
		}, func(r MailAuditReport) uint64 { return r.AppendFailedBytes }},
		{"read failed", func(a *MailAudit) { a.Sink[2].Outcome = ReadFailed; a.Sink[2].Bytes = 0; a.Sink[2].SHA256 = "" }, func(r MailAuditReport) uint64 { return r.ReadFailedBytes }},
		{"integrity failed", func(a *MailAudit) { a.Sink[2].Bytes = 99 }, func(r MailAuditReport) uint64 { return r.IntegrityFailedBytes }},
		{"skipped append", func(a *MailAudit) {
			a.Source[2] = MailSourceReceipt{ID: 3, Outcome: AppendNotAttempted}
			a.Sink[2] = MailSinkReceipt{ID: 3, Outcome: ReadNotAttempted}
		}, func(r MailAuditReport) uint64 { return r.SkippedAppendBytes }},
		{"skipped read", func(a *MailAudit) { a.Sink[2] = MailSinkReceipt{ID: 3, Outcome: ReadNotAttempted} }, func(r MailAuditReport) uint64 { return r.SkippedReadBytes }},
	}
	for _, tc := range edits {
		t.Run(tc.name, func(t *testing.T) {
			a := validMailAudit(t)
			tc.edit(&a)
			r, e := InspectMailAudit(a)
			if e != nil || r.Complete || r.VerifiedBytes != 2 || r.PlannedBytes != 3 || tc.bytes(r) != 1 {
				t.Fatal(r, e)
			}
		})
	}
}

func TestMailAuditEpochChangeNotStableSuccess(t *testing.T) {
	a := validMailAudit(t)
	a.Source[1].Ref.Validity = 2
	a.Sink[1].Ref.Validity = 2
	a.Source[2].Ref.Validity = 2
	a.Sink[2].Ref.Validity = 2
	r, e := InspectMailAudit(a)
	if e != nil || r.Complete || r.GenerationChanges != 1 || r.Verified != 3 || r.VerifiedBytes != 3 {
		t.Fatal(r, e)
	}
}
