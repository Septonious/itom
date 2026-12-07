package manager

import (
	"context"
	"errors"
	"fmt"
	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
	"reflect"
	"strings"
	"time"
)

type accountAdmin interface {
	Folders(context.Context) ([]mailbox.Folder, error)
	PurgeAll(context.Context) (mailbox.PurgeReport, error)
	Close() error
}

func (u *UI) accountMaintenance(cfg servercfg.Config, choice string) error {
	target, err := u.selectAccount(cfg)
	if err != nil {
		return err
	}
	if target.ID == "" {
		return nil
	}
	id := target.Mail.Username
	fmt.Fprintf(u.Out, "Account %s at %q\n", target.Mail.Username, target.Mail.Host)
	if choice == "3" {
		fmt.Fprintln(u.Out, "Removes the account connection from ITOM. Provider mailbox, messages and pending-write journals are preserved. Stop client VPNs and export updated profiles after removal.")
		if err = u.stopped(); err != nil {
			return err
		}
		err = servercfg.Update(u.db(), func(c *servercfg.Config) error {
			for _, a := range c.Accounts {
				if strings.EqualFold(a.Mail.Username, id) && a != target {
					return errors.New("account configuration changed; repeat selection")
				}
			}
			return c.RemoveAccount(target.ID)
		})
		if err == nil {
			fmt.Fprintln(u.Out, "Account removed from ITOM. Export updated profiles using menu item 5.")
		}
		return err
	}
	if err := u.stopped(); err != nil {
		return err
	}
	if err := VerifyCapacityState(u.State); err != nil {
		return err
	}
	fmt.Fprintln(u.Out, "Permanently deletes ALL accessible folders and messages in this account, including non-ITOM mail. INBOX and known system folders (Trash, Spam, SentBox, DraftBox) are emptied in place, never deleted or unsubscribed. Stop all clients using this account. Protected conversations, namespace ownership markers and protected conversations, namespace ownership markers and known-broken legacy folders are skipped untouched. Other accounts are unaffected.")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	dial := u.adminDial
	if dial == nil {
		dial = func(ctx context.Context, cfg mailbox.Config) (accountAdmin, error) {
			return mailbox.DialAdmin(ctx, cfg)
		}
	}
	admin, err := dial(ctx, target.Mail)
	if err != nil {
		return err
	}
	defer admin.Close()
	folders, err := admin.Folders(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(u.Out, "Folders found: %d\n", len(folders))
	for _, f := range folders {
		fmt.Fprintf(u.Out, "  %q\n", f.Name)
	}
	if err = u.stopped(); err != nil {
		return err
	}
	current, err := servercfg.Load(u.db())
	if err != nil {
		return err
	}
	unchanged := false
	for _, a := range current.Accounts {
		if a == target {
			unchanged = true
		}
	}
	if !unchanged {
		return errors.New("account configuration changed; repeat selection")
	}
	fmt.Fprintln(u.Out, "Purging…")
	report, err := admin.PurgeAll(ctx)
	labels := map[string]string{"DELETED": "folder deleted", "KEPT_EMPTY": "folder retained and emptied", "NOT_EMPTIED": "purge not confirmed", "UNKNOWN": "outcome not confirmed", "UNSUBSCRIBE_REFUSED": "could not remove subscription", "SKIPPED_PROTECTED": "protected folder retained untouched", "ABSENT_VERIFIED": "absent in final inventory after an ambiguous command"}
	for _, item := range report.Items {
		fmt.Fprintf(u.Out, "%q — %s", item.Name, labels[item.Outcome])
		if item.Reason != "" {
			fmt.Fprintf(u.Out, " (%s)", item.Reason)
		}
		fmt.Fprintln(u.Out)
	}
	if report.Verified {
		fmt.Fprintln(u.Out, "Verification complete for non-protected folders. Remaining folders:")
		for _, name := range report.Remaining {
			fmt.Fprintf(u.Out, "  %q\n", name)
		}
	} else {
		fmt.Fprintln(u.Out, "Full purge was not confirmed. The result may be partial; open this option again to inspect folders.")
	}
	fmt.Fprintln(u.Out, "ITOM configuration is preserved. Required folders are recreated at startup.")
	return err
}

func (u *UI) waitAdmin(ctx context.Context, d time.Duration) error {
	if u.pauseAdmin != nil {
		return u.pauseAdmin(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// purgeAllAccounts is deliberately serial. It never opens two destructive
// admin connections at once and inserts a cool-down between accounts so a
// provider does not see a burst of DELETE/EXPUNGE operations from ITOM.
func (u *UI) purgeAllAccounts(cfg servercfg.Config) error {
	if err := u.stopped(); err != nil {
		return err
	}
	if err := VerifyCapacityState(u.State); err != nil {
		return err
	}
	if len(cfg.Accounts) == 0 {
		return errors.New("no mail accounts")
	}
	fmt.Fprintln(u.Out, "FULL PURGE: removes all accessible messages and user folders in ALL configured mail accounts. INBOX and known system folders (Trash, Spam, SentBox, DraftBox) are emptied in place, never deleted or unsubscribed; protected conversations, namespace ownership markers and known-broken legacy folders are skipped untouched. Accounts are processed serially with pauses.")
	var failures []string
	for i, account := range cfg.Accounts {
		if i > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := u.waitAdmin(ctx, 2*time.Second)
			cancel()
			if err != nil {
				return err
			}
		}
		fmt.Fprintf(u.Out, "\n[%d/%d] %s — purge started\n", i+1, len(cfg.Accounts), account.Mail.Username)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		purgeErr := u.purgeAccountRetry(ctx, account.Mail)
		cancel()
		if purgeErr == nil {
			fmt.Fprintf(u.Out, "%s — accessible non-protected purge confirmed\n", account.Mail.Username)
			continue
		}
		failures = append(failures, account.Mail.Username+": "+purgeErr.Error())
		fmt.Fprintf(u.Out, "%s — purge not confirmed: %v\n", account.Mail.Username, purgeErr)
	}
	if len(failures) != 0 {
		return fmt.Errorf("full purge completed with errors: %s", strings.Join(failures, "; "))
	}
	fmt.Fprintln(u.Out, "\nAll accessible non-protected mail was purged serially. System folders were retained empty; protected folders and ITOM configuration are preserved.")
	return nil
}

// Retry an explicitly requested offline purge only on a fresh connection.
// After an ambiguous DELETE, the next PurgeAll starts with a fresh LIST,
// rather than replaying the command on a dead socket. Never refund retention
// debt here: only the transport's verified audit may do so.
func (u *UI) purgeAccountRetry(ctx context.Context, cfg mailbox.Config) error {
	dial := u.adminDial
	if dial == nil {
		dial = func(ctx context.Context, cfg mailbox.Config) (accountAdmin, error) {
			return mailbox.DialAdmin(ctx, cfg)
		}
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := u.stopped(); err != nil {
			return err
		}
		if attempt > 0 {
			fmt.Fprintf(u.Out, "%s — retry %d/2 after unconfirmed purge: %v\n", cfg.Username, attempt, last)
			if err := u.waitAdmin(ctx, time.Duration(5*attempt)*time.Second); err != nil {
				return err
			}
			if err := u.stopped(); err != nil {
				return err
			}
		}
		admin, err := dial(ctx, cfg)
		if err != nil {
			last = err
			continue
		}
		report, purgeErr := admin.PurgeAll(ctx)
		closeErr := admin.Close()
		for _, item := range report.Items {
			fmt.Fprintf(u.Out, "%s | %q — %s", cfg.Username, item.Name, item.Outcome)
			if item.Reason != "" {
				fmt.Fprintf(u.Out, " (%s)", item.Reason)
			}
			fmt.Fprintln(u.Out)
		}
		if purgeErr == nil && closeErr == nil && report.Verified {
			// "Verified" is deliberately scoped to accessible folders. The
			// provider-broken protected legacy folders are not empty/deleted
			// proof. Do not make an operator believe they disappeared.
			remaining := make(map[string]bool, len(report.Remaining))
			for _, name := range report.Remaining {
				remaining[name] = true
			}
			protected := 0
			for _, item := range report.Items {
				if item.Outcome == "SKIPPED_PROTECTED" && remaining[item.Name] {
					protected++
					delete(remaining, item.Name)
				}
			}
			if protected > 0 {
				fmt.Fprintf(u.Out, "%s — %d protected folder(s) remain unverified; not a completely empty account\n", cfg.Username, protected)
			}
			return nil
		}
		last = errors.Join(purgeErr, closeErr)
		if last == nil {
			last = errors.New("IMAP_PURGE_INCOMPLETE")
		}
	}
	return last
}

func (u *UI) resetAccounts(selected servercfg.Config) error {
	fmt.Fprintln(u.Out, "RESET ACCOUNTS: removes every stored mail login, password and retired account definition. Clients and server identity remain. Provider messages and accounting journals are preserved. Re-add accounts and export replacement profiles to ALL clients before starting again.")
	answer, err := u.ask("Type RESET ACCOUNTS to continue")
	if err != nil || answer != "RESET ACCOUNTS" {
		return err
	}
	if err = u.stopped(); err != nil {
		return err
	}
	err = servercfg.Update(u.db(), func(current *servercfg.Config) error {
		if !reflect.DeepEqual(current.Accounts, selected.Accounts) || !reflect.DeepEqual(current.Retired, selected.Retired) || current.AccountNamespace != selected.AccountNamespace {
			return errors.New("account configuration changed; repeat reset")
		}
		return current.ResetAccounts()
	})
	if err == nil {
		fmt.Fprintln(u.Out, "Accounts database cleared. Add mail accounts, re-export every client profile, then start the service.")
	}
	return err
}
