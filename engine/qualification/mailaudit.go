package qualification

// This file audits a finite, ordinary-message local mailbox fixture. It does
// not generate transport traffic, select packet sizes or estimate link capacity.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const mailAuditLimit = 4096
const mailLiteralLimit = 64 << 20

type MailSpec struct {
	ID     uint32
	Bytes  uint64
	SHA256 string
}

type MailManifest struct {
	Fixture  string
	Messages []MailSpec
}

// MailDigest binds the complete literal, not a decoded MIME body.
func MailDigest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func (m MailManifest) Digest() (string, error) {
	if m.Fixture != "loopback-mail-v1" || len(m.Messages) == 0 || len(m.Messages) > mailAuditLimit {
		return "", errors.New("invalid local mailbox manifest")
	}
	seen := make(map[uint32]bool, len(m.Messages))
	for _, s := range m.Messages {
		if s.ID == 0 || seen[s.ID] || s.Bytes == 0 || s.Bytes > mailLiteralLimit || !canonicalMailHash(s.SHA256) {
			return "", errors.New("invalid or duplicate planned message")
		}
		seen[s.ID] = true
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return MailDigest(b), nil
}

func canonicalMailHash(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == s
}

// Exact identity includes mailbox generation. A UID alone is not sufficient.
type MailIdentity struct {
	Mailbox       string
	Validity, UID uint32
}

func (r MailIdentity) valid() bool { return r.Mailbox == "INBOX" && r.Validity != 0 && r.UID != 0 }

type AppendOutcome string

const (
	AppendConfirmed    AppendOutcome = "confirmed"
	AppendUncertain    AppendOutcome = "uncertain"
	AppendFailed       AppendOutcome = "failed"
	AppendNotAttempted AppendOutcome = "not_attempted"
)

type ReadOutcome string

const (
	ReadCompleted    ReadOutcome = "completed"
	ReadFailed       ReadOutcome = "failed"
	ReadNotAttempted ReadOutcome = "not_attempted"
)

type MailSourceReceipt struct {
	ID                uint32
	Bytes             uint64
	SHA256            string
	Started, Finished time.Duration
	Outcome           AppendOutcome
	Ref               MailIdentity
}
type MailSinkReceipt struct {
	ID                uint32
	Bytes             uint64
	SHA256            string
	Started, Finished time.Duration
	Outcome           ReadOutcome
	Ref               MailIdentity
}

type MailAudit struct {
	Manifest       MailManifest
	ManifestSHA256 string
	Duration       time.Duration
	Source         []MailSourceReceipt
	Sink           []MailSinkReceipt
}

type MailAuditReport struct {
	Planned, Confirmed, Uncertain, AppendFailures, ReadFailures, IntegrityFailures, Verified                       int
	SkippedAppends, SkippedReads                                                                                   int
	GenerationChanges                                                                                              int
	UncertainBytes, AppendFailedBytes, SkippedAppendBytes, SkippedReadBytes, ReadFailedBytes, IntegrityFailedBytes uint64
	PlannedBytes, VerifiedBytes                                                                                    uint64
	AppendLatency, ReadLatency, VerifiedLatency                                                                    Distribution
	Complete                                                                                                       bool
}

func validMailSpan(start, end, limit time.Duration) bool {
	return start >= 0 && end > start && end <= limit
}

// InspectMailAudit validates separate source and sink records for a finite
// sequential local fixture. Every declared message needs both a source record
// and a sink record, even on failure. A structurally complete failing trial is
// retained as a report, never converted into successful timing samples.
// This is evidence validation, not cryptographic attestation of collection.
func InspectMailAudit(a MailAudit) (r MailAuditReport, err error) {
	digest, err := a.Manifest.Digest()
	if err != nil {
		return r, err
	}
	if digest != a.ManifestSHA256 || a.Duration <= 0 || len(a.Source) != len(a.Manifest.Messages) || len(a.Sink) != len(a.Manifest.Messages) {
		return r, errors.New("manifest mismatch or incomplete mailbox receipts")
	}
	source := make(map[uint32]MailSourceReceipt, len(a.Source))
	sink := make(map[uint32]MailSinkReceipt, len(a.Sink))
	for _, v := range a.Source {
		if _, ok := source[v.ID]; ok {
			return r, errors.New("duplicate source receipt")
		}
		source[v.ID] = v
	}
	for _, v := range a.Sink {
		if _, ok := sink[v.ID]; ok {
			return r, errors.New("duplicate sink receipt")
		}
		sink[v.ID] = v
	}
	refs := make(map[MailIdentity]bool, len(a.Source))
	var appendTimes, readTimes, verifiedTimes []time.Duration
	var prevEnd time.Duration
	var halted bool
	var lastValidity uint32
	for _, spec := range a.Manifest.Messages {
		s, sok := source[spec.ID]
		d, dok := sink[spec.ID]
		if !sok || !dok {
			return r, fmt.Errorf("missing receipt for message %d", spec.ID)
		}
		r.Planned++
		r.PlannedBytes += spec.Bytes
		if s.Outcome == AppendNotAttempted {
			if s.Bytes != 0 || s.SHA256 != "" || s.Started != 0 || s.Finished != 0 || s.Ref != (MailIdentity{}) || !unattemptedRead(d) {
				return r, errors.New("unattempted APPEND cannot claim observation")
			}
			r.SkippedAppends++
			r.SkippedAppendBytes += spec.Bytes
			halted = true
			continue
		}
		if halted || !validMailSpan(s.Started, s.Finished, a.Duration) || s.Started < prevEnd || s.Bytes != spec.Bytes || s.SHA256 != spec.SHA256 {
			return r, fmt.Errorf("invalid source receipt for message %d", spec.ID)
		}
		prevEnd = s.Finished
		switch s.Outcome {
		case AppendConfirmed:
			if !s.Ref.valid() || refs[s.Ref] {
				return r, errors.New("invalid or reused APPEND identity")
			}
			refs[s.Ref] = true
			if lastValidity != 0 && lastValidity != s.Ref.Validity {
				r.GenerationChanges++
			}
			lastValidity = s.Ref.Validity
			r.Confirmed++
			appendTimes = append(appendTimes, s.Finished-s.Started)
		case AppendUncertain, AppendFailed:
			if s.Ref != (MailIdentity{}) || !unattemptedRead(d) {
				return r, errors.New("nonconfirmed APPEND must have explicit unattempted read")
			}
			if s.Outcome == AppendUncertain {
				r.Uncertain++
				r.UncertainBytes += spec.Bytes
			} else {
				r.AppendFailures++
				r.AppendFailedBytes += spec.Bytes
			}
			continue
		default:
			return r, errors.New("unknown APPEND outcome")
		}
		if d.Outcome == ReadNotAttempted {
			if !unattemptedRead(d) {
				return r, errors.New("unattempted read cannot claim observation")
			}
			r.SkippedReads++
			r.SkippedReadBytes += spec.Bytes
			halted = true
			continue
		}
		if d.Ref != s.Ref || !validMailSpan(d.Started, d.Finished, a.Duration) || d.Started < s.Finished {
			return r, fmt.Errorf("invalid read identity or clock for message %d", spec.ID)
		}
		prevEnd = d.Finished
		switch d.Outcome {
		case ReadFailed:
			if d.Bytes != 0 || d.SHA256 != "" {
				return r, errors.New("failed read cannot claim payload")
			}
			r.ReadFailures++
			r.ReadFailedBytes += spec.Bytes
		case ReadCompleted:
			if d.Bytes > mailLiteralLimit || !canonicalMailHash(d.SHA256) {
				return r, errors.New("invalid receiver digest or size")
			}
			readTimes = append(readTimes, d.Finished-d.Started)
			if d.Bytes != spec.Bytes || d.SHA256 != spec.SHA256 {
				r.IntegrityFailures++
				r.IntegrityFailedBytes += spec.Bytes
				continue
			}
			r.Verified++
			r.VerifiedBytes += d.Bytes
			verifiedTimes = append(verifiedTimes, d.Finished-s.Started)
		default:
			return r, errors.New("unknown or unattempted read for confirmed APPEND")
		}
	}
	// Empty distributions remain unknown, not zero-duration successes.
	if len(appendTimes) > 0 {
		r.AppendLatency, err = RTT(appendTimes)
		if err != nil {
			return r, err
		}
	}
	if len(readTimes) > 0 {
		r.ReadLatency, err = RTT(readTimes)
		if err != nil {
			return r, err
		}
	}
	if len(verifiedTimes) > 0 {
		r.VerifiedLatency, err = RTT(verifiedTimes)
		if err != nil {
			return r, err
		}
	}
	// Every planned literal is assigned to exactly one outcome, even if a
	// receiver reports a different number of bytes. The fixed fixture is
	// qualified only within one stable mailbox generation; an observed epoch
	// change remains valid evidence but is not a successful stable trial.
	if r.VerifiedBytes+r.UncertainBytes+r.AppendFailedBytes+r.SkippedAppendBytes+r.SkippedReadBytes+r.ReadFailedBytes+r.IntegrityFailedBytes != r.PlannedBytes {
		return r, errors.New("mail audit byte accounting mismatch")
	}
	r.Complete = r.Verified == r.Planned && r.VerifiedBytes == r.PlannedBytes && r.GenerationChanges == 0
	return r, nil
}

func unattemptedRead(d MailSinkReceipt) bool {
	return d.Outcome == ReadNotAttempted && d.Started == 0 && d.Finished == 0 && d.Ref == (MailIdentity{}) && d.Bytes == 0 && d.SHA256 == ""
}
