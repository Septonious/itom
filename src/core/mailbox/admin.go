package mailbox

import (
	"context"
	"errors"
	"fmt"
	imap "github.com/emersion/go-imap/v2"
	"sort"
	"strings"
	"time"
)

// Admin is deliberately separate from the transport's folder-scoped Client.
// Only a confirmed, offline maintenance operation should use it.
type Admin struct {
	client *Client
	pace   time.Duration
	redial func(context.Context) (*Client, error)
}
type Folder struct {
	Name      string
	Delimiter rune
}
type PurgeItem struct{ Name, Outcome string }
type PurgeReport struct {
	Items     []PurgeItem
	Remaining []string
	Verified  bool
}

func DialAdmin(ctx context.Context, cfg Config) (*Admin, error) {
	c, err := dialMode(ctx, cfg, nil, nil, true)
	if err != nil {
		return nil, err
	}
	return &Admin{client: c, pace: 350 * time.Millisecond, redial: func(ctx context.Context) (*Client, error) { return dialMode(ctx, cfg, nil, nil, true) }}, nil
}
func (a *Admin) Close() error { return a.client.Close() }
func (a *Admin) wait(ctx context.Context) error {
	if a.pace <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(a.pace)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
func commandRefused(err error) bool {
	var status *imap.Error
	return errors.As(err, &status) && status.Type == imap.StatusResponseTypeNo
}

// A tagged NO is a known command refusal, not an ambiguous broken connection.
func (a *Admin) command(ctx context.Context, fn func() error) error {
	var refused error
	err := a.client.operation(ctx, "", func() error {
		err := fn()
		if commandRefused(err) {
			refused = err
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	return refused
}

func (a *Admin) Folders(ctx context.Context) ([]Folder, error) {
	var result []Folder
	err := a.command(ctx, func() error {
		cmd := a.client.c.List("", "*", nil)
		defer cmd.Close()
		seen := map[string]bool{}
		for row := cmd.Next(); row != nil; row = cmd.Next() {
			if len(result) >= 4096 || len(row.Mailbox) == 0 || len(row.Mailbox) > 1024 || strings.ContainsAny(row.Mailbox, "\r\n\x00") || seen[row.Mailbox] {
				a.client.conn.Close()
				return ErrLimit
			}
			seen[row.Mailbox] = true
			result = append(result, Folder{Name: row.Mailbox, Delimiter: row.Delim})
		}
		return cmd.Close()
	})
	return result, err
}

func folderDepth(f Folder) int {
	if f.Delimiter == 0 {
		return 0
	}
	return strings.Count(f.Name, string(f.Delimiter))
}

// Empty uses silent UID STORE then CLOSE (no unbounded EXPUNGE response list).
// It checks that the mailbox is empty after completion. New incoming mail can
// make that check fail; a bounded maintenance pass must not chase it forever.
func (a *Admin) empty(ctx context.Context, name string) error {
	var count uint32
	if err := a.command(ctx, func() error {
		s, err := a.client.selectFolder(name)
		if err == nil {
			count = s.NumMessages
		}
		return err
	}); err != nil {
		return err
	}
	if count != 0 {
		if err := a.command(ctx, func() error {
			return a.client.c.Store(imap.UIDSet{{Start: 1, Stop: 0}}, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close()
		}); err != nil {
			return err
		}
	}
	if err := a.command(ctx, func() error { return a.client.c.UnselectAndExpunge().Wait() }); err != nil {
		return err
	}
	if err := a.wait(ctx); err != nil {
		return err
	}
	if err := a.command(ctx, func() error {
		s, err := a.client.selectFolder(name)
		if err == nil {
			count = s.NumMessages
		}
		return err
	}); err != nil {
		return err
	}
	if err := a.command(ctx, func() error { return a.client.c.UnselectAndExpunge().Wait() }); err != nil {
		return err
	}
	if err := a.wait(ctx); err != nil {
		return err
	}
	if count != 0 {
		return fmt.Errorf("IMAP_MAILBOX_NOT_EMPTY")
	}
	return nil
}

// Keep ordinary provider system folders rather than deleting and recreating
// them. The operator's explicit purge still empties their contents; this rule
// does not protect legacy ITOM folders or affect installation/startup.
func systemFolder(name string) bool {
	switch strings.ToLower(name) {
	case "inbox", "sentbox", "trash", "spam", "draftbox":
		return true
	}
	return false
}

// purgeFolder returns whether the mailbox was kept and verified empty. An
// ambiguous outcome must end this connection's use before any further command.
func (a *Admin) purgeFolder(ctx context.Context, name string, report *PurgeReport) (bool, error) {
	deleted := false
	if !systemFolder(name) {
		err := a.command(ctx, func() error { return a.client.c.Delete(name).Wait() })
		if err == nil {
			deleted = true
		} else if !commandRefused(err) {
			report.Items = append(report.Items, PurgeItem{name, "UNKNOWN"})
			return false, err
		}
	}
	if !deleted {
		if err := a.empty(ctx, name); err != nil {
			report.Items = append(report.Items, PurgeItem{name, "NOT_EMPTIED"})
			return false, err
		}
		if !systemFolder(name) {
			err := a.command(ctx, func() error { return a.client.c.Delete(name).Wait() })
			if err == nil {
				deleted = true
			} else if !commandRefused(err) {
				report.Items = append(report.Items, PurgeItem{name, "UNKNOWN"})
				return false, err
			}
		}
	}
	if deleted {
		report.Items = append(report.Items, PurgeItem{name, "DELETED"})
		err := a.command(ctx, func() error { return a.client.c.Unsubscribe(name).Wait() })
		if err != nil && !commandRefused(err) {
			report.Items = append(report.Items, PurgeItem{name, "UNSUBSCRIBE_UNKNOWN"})
			return false, err
		}
		if err != nil {
			report.Items = append(report.Items, PurgeItem{name, "UNSUBSCRIBE_REFUSED"})
		}
		return false, nil
	}
	report.Items = append(report.Items, PurgeItem{name, "KEPT_EMPTY"})
	return true, nil
}

// reopenInventory never overlaps admin sockets and never replays an ambiguous
// DELETE. It establishes a fresh read-only inventory before subsequent work.
func (a *Admin) reopenInventory(ctx context.Context) (map[string]bool, error) {
	_ = a.client.conn.Close()
	_ = a.client.Close()
	if a.redial == nil {
		return nil, errors.New("IMAP_PURGE_RECONNECT_UNAVAILABLE")
	}
	if err := a.wait(ctx); err != nil {
		return nil, err
	}
	c, err := a.redial(ctx)
	if err != nil {
		return nil, err
	}
	a.client = c
	folders, err := a.Folders(ctx)
	if err != nil {
		return nil, err
	}
	return inventorySet(folders), nil
}
func inventorySet(folders []Folder) map[string]bool {
	m := make(map[string]bool, len(folders))
	for _, f := range folders {
		m[f.Name] = true
	}
	return m
}

// PurgeAll is explicitly destructive to ALL accessible mail in this account.
// A single ambiguous legacy folder cannot block the independent remainder.
// Recovery is bounded to four fresh connections per pass and does not change
// any transport quota ledger. Final inventory is required even after a tagged
// DELETE; an unresolved or newly appeared folder prevents a success result.
func (a *Admin) PurgeAll(ctx context.Context) (PurgeReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var report PurgeReport
	folders, err := a.Folders(ctx)
	if err != nil {
		return report, err
	}
	sort.Slice(folders, func(i, j int) bool {
		x, y := folderDepth(folders[i]), folderDepth(folders[j])
		if x != y {
			return x > y
		}
		return folders[i].Name > folders[j].Name
	})
	present := inventorySet(folders)
	keptEmpty := map[string]bool{}
	unknown := map[string]bool{}
	reconnects := 0
	for i, f := range folders {
		if !present[f.Name] {
			continue
		}
		if i > 0 {
			if err = a.wait(ctx); err != nil {
				return report, err
			}
		}
		kept, err := a.purgeFolder(ctx, f.Name, &report)
		if err == nil {
			if kept {
				keptEmpty[f.Name] = true
			} else {
				delete(present, f.Name)
			}
			continue
		}
		unknown[f.Name] = true
		if commandRefused(err) {
			continue
		}
		if reconnects >= 4 {
			return report, errors.New("IMAP_PURGE_RECONNECT_LIMIT")
		}
		reconnects++
		present, err = a.reopenInventory(ctx)
		if err != nil {
			return report, err
		}
		// Skip the failed folder for this pass even when still present. Only a
		// fresh subsequent operator/manager pass may attempt it again.
	}
	after, err := a.Folders(ctx)
	if err != nil {
		return report, err
	}
	final := inventorySet(after)
	failed := false
	for _, f := range folders {
		if systemFolder(f.Name) && !final[f.Name] {
			failed = true
		}
	}
	for _, f := range after {
		report.Remaining = append(report.Remaining, f.Name)
		if !keptEmpty[f.Name] {
			failed = true
		}
	}
	for name := range unknown {
		if !final[name] && !systemFolder(name) {
			report.Items = append(report.Items, PurgeItem{name, "ABSENT_VERIFIED"})
		} else {
			failed = true
		}
	}
	report.Verified = !failed
	if failed {
		return report, errors.New("IMAP_PURGE_INCOMPLETE")
	}
	return report, nil
}
