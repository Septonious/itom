package tunnel

import (
	mailstream "itom.local/mailstream"
	"testing"
)

func TestSessionCleanupReporting(t *testing.T) {
	var prev cleanupSummary
	var lines []string
	log := func(s string) { lines = append(lines, s) }
	m := mailstream.MailSnapshot{Lines: []mailstream.MailAccountSnapshot{
		{Account: "private", IdleAuditComplete: true, RemainingSessionFolders: 2, UnverifiedFolders: 3, SessionFoldersDeleted: 7},
		{Account: "secret", RemainingSessionFolders: 6, SessionFoldersDeleted: 4},
	}}
	prev.observe(m, log)
	prev.observe(m, log)
	m.Lines[0].RemainingSessionFolders = 0
	m.Lines[1].IdleAuditComplete = true
	m.Lines[1].RemainingSessionFolders = 0
	prev.observe(m, log)
	if len(lines) != 2 || lines[0] != "event=session_cleanup audited=1/2 remaining=2 deleted_total=11 unverified_total=3 paused=false" || lines[1] != "event=session_cleanup audited=2/2 remaining=0 deleted_total=11 unverified_total=3 paused=false" {
		t.Fatal(lines)
	}
}
