package mailstream

import (
	"context"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
)

// Match the RC12 field inventory by count only. No account IDs, mailbox
// names, credentials or message contents from the capture belong here.
func TestRC13FieldInventoryAfterPrimaryRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	accounts, counts := applicationMailServerAccounts(t, true, false, nil, nil, 15)
	state := t.TempDir()
	l := &IMAPLink{identity: "field-inventory"}
	store, err := openRetention(state, l.identity, false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		id := SessionID{byte(i)}
		if err := store.bindFolderSession(folderSession(id), id); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.close(); err != nil {
		t.Fatal(err)
	}
	for i, account := range accounts {
		p, err := openMailPipe(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		seedNamespace(t, p, l.identity)
		for _, out := range []bool{false, true} {
			seedCollectionFolder(t, p, l.controlFolder(out), 0)
		}
		seedCollectionFolder(t, p, "personal", 1)
		if i < 8 {
			for j := 1; j <= 4; j++ {
				id := SessionID{byte(j)}
				if j <= 2 {
					// An older sweep already emptied the session marker. The restart
					// must recover the full ID from the durable binding on each account.
					seedCollectionFolder(t, p, l.folderPrefix()+"-SU-"+folderSession(id)+"-0", 0)
				} else if err := l.bindSessionNamespace(ctx, p, id); err != nil {
					t.Fatal(err)
				}
				for _, out := range []bool{false, true} {
					seedCollectionFolder(t, p, l.segmentFolder(id, out, 0), 1)
					if j <= 2 {
						seedCollectionFolder(t, p, l.parkingFolder(id, out), 0)
						seedCollectionFolder(t, p, l.segmentFolder(id, out, 1), 0)
					}
				}
			}
		}
		p.close()
	}
	start := time.Now()
	server, err := NewStoredIMAPLink(ctx, l.identity, accounts, false, state)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	waitRetention(t, ctx, func() bool {
		snap := server.Snapshot()
		for _, line := range snap.Lines {
			if !line.IdleAuditComplete || line.RemainingSessionFolders != 0 {
				return false
			}
		}
		return len(snap.Lines) == len(accounts)
	}, "primary failed to confirm empty session inventory")
	if n := counts.delete.Load(); n != 160 {
		t.Fatalf("DELETE attempts %d, want 160", n)
	}
	t.Logf("15 accounts, 160 session names, 30 shared controls, idle audit after %s", time.Since(start))
	for _, account := range accounts {
		p, err := openMailPipe(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := p.client.List("", l.folderPrefix()+"-*", nil).Collect()
		if err != nil || len(rows) != 2 {
			t.Fatal("unexpected session leftovers", len(rows), err)
		}
		for _, row := range rows {
			if !bootstrapControlFolder(row.Mailbox) {
				t.Fatal("shared control replaced")
			}
		}
		for _, name := range []string{"personal", l.ownerFolder()} {
			status, err := p.client.Status(name, &imap.StatusOptions{NumMessages: true}).Wait()
			if err != nil || status.NumMessages == nil || *status.NumMessages != 1 {
				t.Fatal("protected mailbox changed", err)
			}
		}
		p.close()
	}
}
