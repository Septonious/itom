package manager

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"itom.local/core/mailbox"
)

type purgeRetryAdmin struct {
	report mailbox.PurgeReport
	err    error
	closed bool
	calls  int
}

func (a *purgeRetryAdmin) Folders(context.Context) ([]mailbox.Folder, error) { return nil, nil }
func (a *purgeRetryAdmin) PurgeAll(context.Context) (mailbox.PurgeReport, error) {
	a.calls++
	return a.report, a.err
}
func (a *purgeRetryAdmin) Close() error { a.closed = true; return nil }
func TestPurgeRetryFreshConnection(t *testing.T) {
	for _, success := range []bool{true, false} {
		u := New(t.TempDir())
		u.Out = io.Discard
		u.stoppedCheck = func() error { return nil }
		u.pauseAdmin = func(context.Context, time.Duration) error { return nil }
		first := &purgeRetryAdmin{err: io.ErrUnexpectedEOF}
		second := &purgeRetryAdmin{err: context.DeadlineExceeded}
		third := &purgeRetryAdmin{report: mailbox.PurgeReport{Verified: success}}
		if !success {
			third.err = errors.New("provider refused")
		}
		attempts := []*purgeRetryAdmin{first, second, third}
		n := 0
		u.adminDial = func(context.Context, mailbox.Config) (accountAdmin, error) {
			if n >= len(attempts) {
				t.Fatal("unbounded retry")
			}
			if n > 0 && !attempts[n-1].closed {
				t.Fatal("overlapping admin sockets")
			}
			a := attempts[n]
			n++
			return a, nil
		}
		err := u.purgeAccountRetry(context.Background(), mailbox.Config{Username: "fixture"})
		if (err == nil) != success || n != 3 {
			t.Fatalf("success=%v err=%v attempts=%d", success, err, n)
		}
		for _, a := range attempts {
			if !a.closed || a.calls != 1 {
				t.Fatal("ambiguous connection reused or leaked")
			}
		}
	}
}

func TestRC2FieldProtectedPurgeReportsPartialScope(t *testing.T) {
	const legacy = "itom-1a87c0b9-43332050-6270134fcdf5ee2d-up-session-v2"
	u := New(t.TempDir())
	var out bytes.Buffer
	u.Out = &out
	u.stoppedCheck = func() error { return nil }
	a := &purgeRetryAdmin{report: mailbox.PurgeReport{Verified: true, Remaining: []string{legacy, "INBOX"}, Items: []mailbox.PurgeItem{{Name: legacy, Outcome: "SKIPPED_PROTECTED"}, {Name: "INBOX", Outcome: "KEPT_EMPTY"}}}}
	u.adminDial = func(context.Context, mailbox.Config) (accountAdmin, error) { return a, nil }
	if err := u.purgeAccountRetry(context.Background(), mailbox.Config{Username: "fixture"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 protected legacy folder(s) remain unverified; not a completely empty account") {
		t.Fatal(out.String())
	}
	if a.calls != 1 || !a.closed {
		t.Fatal("protected folder caused retry or leaked socket")
	}
}
