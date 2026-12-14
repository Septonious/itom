package tunnel

import (
	"fmt"
	mailstream "itom.local/mailstream"
)

// Session traces are cleared on disconnect. Keep only changes to aggregate
// cleanup progress in the manager log, without mailbox names or user IDs.
type cleanupSummary struct {
	audited, total, remaining int
	deleted, unverified       uint64
	paused                    bool
}

func (last *cleanupSummary) observe(mail mailstream.MailSnapshot, log func(string)) {
	next := cleanupSummary{total: len(mail.Lines), paused: mail.Reclamation.Paused}
	for _, line := range mail.Lines {
		next.deleted += line.SessionFoldersDeleted
		next.unverified += line.UnverifiedFolders
		if line.IdleAuditComplete {
			next.audited++
			next.remaining += line.RemainingSessionFolders
		}
	}
	if next == *last {
		return
	}
	*last = next
	log(fmt.Sprintf("event=session_cleanup audited=%d/%d remaining=%d deleted_total=%d unverified_total=%d paused=%t", next.audited, next.total, next.remaining, next.deleted, next.unverified, next.paused))
}
