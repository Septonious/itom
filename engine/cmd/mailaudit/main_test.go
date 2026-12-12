package main

import (
	"bytes"
	"encoding/json"
	"itom.local/engine/qualification"
	"strings"
	"testing"
	"time"
)

func TestCheckMailAudit(t *testing.T) {
	h := qualification.MailDigest([]byte("ordinary message"))
	m := qualification.MailManifest{Fixture: "loopback-mail-v1", Messages: []qualification.MailSpec{{ID: 1, Bytes: 16, SHA256: h}}}
	d, e := m.Digest()
	if e != nil {
		t.Fatal(e)
	}
	ref := qualification.MailIdentity{Mailbox: "INBOX", Validity: 1, UID: 1}
	a := qualification.MailAudit{Manifest: m, ManifestSHA256: d, Duration: time.Second, Source: []qualification.MailSourceReceipt{{ID: 1, Bytes: 16, SHA256: h, Started: 0, Finished: time.Millisecond, Outcome: qualification.AppendConfirmed, Ref: ref}}, Sink: []qualification.MailSinkReceipt{{ID: 1, Bytes: 16, SHA256: h, Started: time.Millisecond, Finished: 2 * time.Millisecond, Outcome: qualification.ReadCompleted, Ref: ref}}}
	run := func(code int, valid, complete bool) {
		b, _ := json.Marshal(a)
		var out bytes.Buffer
		if got := check(bytes.NewReader(b), &out); got != code {
			t.Fatal(got, out.String())
		}
		var r response
		if e := json.Unmarshal(out.Bytes(), &r); e != nil || r.Valid != valid || r.Complete != complete {
			t.Fatal(r, e)
		}
	}
	run(0, true, true)
	a.Sink[0].SHA256 = qualification.MailDigest([]byte("wrong"))
	run(1, true, false)
	a.Sink[0].ID = 2
	run(2, false, false)
}
func TestCheckRejectsUnknownAndTrailing(t *testing.T) {
	for _, s := range []string{`{"unknown":1}`, `{} {}`, `not JSON`} {
		var out bytes.Buffer
		if check(strings.NewReader(s), &out) != 2 {
			t.Fatal(out.String())
		}
	}
}

func TestCheckRejectsDuplicateFields(t *testing.T) {
	var out bytes.Buffer
	if check(strings.NewReader(`{"Duration":1,"duration":2}`), &out) != 2 || !strings.Contains(out.String(), "duplicate JSON field") {
		t.Fatal(out.String())
	}
}
