package mailstream

import (
	"bytes"
	"context"
	"encoding/hex"
	"strings"
	"time"

	imap "github.com/emersion/go-imap/v2"
)

// Keep the full-ID marker until its session's DATA and parking names have
// been processed, including when a sweep spans several logins.
func (l *IMAPLink) sessionMarker(folder string) bool {
	_, ok := l.compactSession(folder)
	return ok && folder[5:7] == "SU"
}

// An empty marker can be left by an interrupted retirement or an older
// release. Only a local full-ID binding can authorize it in that case.
// Conversely, a valid marker can survive a server restart with a lost ledger.
func (l *IMAPLink) retirementProof(p *mailPipe, alias string) (bool, error) {
	l.mu.Lock()
	id := l.folderSessions[alias]
	l.mu.Unlock()
	bound := id != (SessionID{}) && folderSession(id) == alias
	name := l.folderPrefix() + "-SU-" + alias + "-0"
	rows, err := p.client.List("", name, nil).Collect()
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return bound, nil
	}
	if len(rows) != 1 || rows[0].Mailbox != name {
		return false, errFolderOwner
	}
	box, err := p.client.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return false, err
	}
	if box == nil || box.UIDValidity == 0 || box.NumMessages > 1 {
		return false, errFolderOwner
	}
	if box.NumMessages == 0 {
		return bound, nil
	}
	body, err := p.readOwnerProof()
	if err != nil {
		return false, err
	}
	var actual SessionID
	raw := bytes.TrimSuffix(body[bytes.LastIndexByte(body, '/')+1:], []byte("\r\n"))
	if len(raw) != hex.EncodedLen(len(actual)) {
		return false, errFolderOwner
	}
	if _, err = hex.Decode(actual[:], raw); err != nil || actual == (SessionID{}) || folderSession(actual) != alias || (id != (SessionID{}) && id != actual) || !bytes.Equal(body, l.sessionProof(actual)) {
		return false, errFolderOwner
	}
	return true, nil
}

// An exception permitting a quarantined UID audit while a different user
// is active must never permit a provider-wide metadata lock.
func (c *ReclamationCoordinator) canRetire() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active && c.idleStop != nil && len(c.sessions) == 0 && len(c.pendingHandshakes) == 0 && time.Since(c.quietSince) >= 5*time.Second
}

// The reader and writers are joined before sessionEnded releases the fence.
// Never issue DELETE on a selected mailbox or use CLOSE (implicit expunge).
// A lost tagged response is reconciled by the next exact LIST, not a blind
// retry. An empty-folder audit is separate from proof of physical absence.
func (a *mailAccountState) retireEmpty(ctx context.Context, p *mailPipe, folder string, validity uint32) error {
	l := a.link
	c := l.reclaimer
	if l.client || strings.HasPrefix(folder, l.legacyFolderPrefix()+"-c-") || !l.obsoleteFolder(folder, SessionID{}) || validity == 0 || !c.canRetire() {
		return context.Canceled
	}
	c.stage("retirement_park")
	if _, err := p.client.Select(l.ownerFolder(), &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	s, err := p.inventoryMailbox(folder, &imap.StatusOptions{NumMessages: true, UIDValidity: true})
	if err != nil {
		return err
	}
	if s == nil || s.UIDValidity != validity || s.NumMessages == nil || *s.NumMessages != 0 {
		return ErrProtocol
	}
	if ctx.Err() != nil || !c.canRetire() {
		return context.Canceled
	}
	c.stage("retirement_delete")
	if err = p.client.Delete(folder).Wait(); err != nil && !nonexistent(err) {
		return err
	}
	c.stage("retirement_verify")
	rows, err := p.client.List("", folder, nil).Collect()
	if err != nil {
		return err
	}
	if len(rows) != 0 {
		return ErrProtocol
	}
	a.mu.Lock()
	a.maintenance.deletedFolders++
	a.mu.Unlock()
	return nil
}

// Live pressure still has the original UID-only collection path. Metadata
// retirement runs exclusively on the server's interruptible idle connection.
func (a *mailAccountState) collectHistorical(ctx context.Context, p *mailPipe, folder string, idle bool, limit uint64) (bool, error) {
	l := a.link
	c := l.reclaimer
	alias, compact := l.compactSession(folder)
	retire := idle && !l.client && c.canRetire()
	if !retire && l.sessionMarker(folder) {
		return true, nil
	}
	if retire {
		c.folder(folder)
		c.stage("retirement_proof")
		rows, err := p.client.List("", folder, nil).Collect()
		if err != nil {
			return false, err
		}
		if len(rows) == 0 {
			return true, nil
		}
		if len(rows) != 1 || rows[0].Mailbox != folder {
			return false, errFolderOwner
		}
		if compact {
			proved, err := l.retirementProof(p, alias)
			if err != nil {
				return false, err
			}
			if proved && l.sessionMarker(folder) {
				// A wildcard inventory may omit a sibling. Recheck the
				// alias before removing the last recovery proof.
				siblings, err := p.client.List("", l.folderPrefix()+"-*-"+alias+"-*", nil).Collect()
				if err != nil {
					return false, err
				}
				for _, row := range siblings {
					if other, ok := l.compactSession(row.Mailbox); ok && other == alias && row.Mailbox != folder {
						return true, nil
					}
				}
			}
			if !proved {
				a.mu.Lock()
				a.maintenance.unverifiedFolders++
				a.mu.Unlock()
				return true, nil
			}
		} else if strings.HasPrefix(folder, l.legacyFolderPrefix()+"-c-") {
			// Previous persistent discovery folders never identify a session.
			retire = false
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	proof, _, complete, err := p.collectPrefix(c, folder, uidWatermark{}, true, limit)
	if err != nil || !complete || proof.Validity == 0 {
		return complete, err
	}
	if retire {
		if err := a.retireEmpty(ctx, p, folder, proof.Validity); err != nil {
			return false, err
		}
	}
	a.mu.Lock()
	a.maintenance.emptiedFolders++
	a.mu.Unlock()
	return true, nil
}
