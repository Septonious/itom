package mailstream

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	bolt "go.etcd.io/bbolt"
)

var errFolderOwner = errors.New("MAILSTREAM_FOLDER_OWNER_CONFLICT")

// A compact namespace is claimed by one atomic CREATE of an ownership box.
// A different profile that maps to the same four characters must fail closed.
// A missing/empty/ambiguous ownership box is never inferred to belong to us.
// Use a dedicated metadata folder outside the DATA/control inventory.
func (l *IMAPLink) bindFolderNamespace(ctx context.Context, p *mailPipe, serverCreates bool) error {
	return bindOwner(ctx, p, l.ownerFolder(), l.folderPrefix()+"-*", l.ownerProof(), !(l.client && serverCreates))
}
func (l *IMAPLink) bindSessionNamespace(ctx context.Context, p *mailPipe, id SessionID) error {
	alias := folderSession(id)
	name := l.folderPrefix() + "-SU-" + alias + "-0"
	proof := l.sessionProof(id)
	return bindOwner(ctx, p, name, l.folderPrefix()+"-*-"+alias+"-*", proof, true)
}
func (l *IMAPLink) sessionProof(id SessionID) []byte {
	return []byte("From: transport@itom.invalid\r\nTo: transport@itom.invalid\r\nSubject: ITOM session namespace\r\n\r\n" + l.legacyFolderPrefix() + "/" + hex.EncodeToString(id[:]) + "\r\n")
}
func bindOwner(ctx context.Context, p *mailPipe, name, pattern string, proof []byte, create bool) error {
	deadline := time.Now().Add(3 * time.Second)
	for {
		rows, e := p.client.List("", name, nil).Collect()
		if e != nil {
			return e
		}
		present := false
		for _, row := range rows {
			if row.Mailbox == name {
				present = true
			} else {
				return errFolderOwner
			}
		}
		if !present && create {
			// Do not claim a lost ownership fence over existing short-name mailboxes.
			scope, e := p.client.List("", pattern, nil).Collect()
			if e != nil {
				return e
			}
			if len(scope) != 0 {
				// Another endpoint may have finished claiming while LIST was running.
				exact, e := p.client.List("", name, nil).Collect()
				if e != nil {
					return e
				}
				if !listedControlFolder(exact, name) {
					return errFolderOwner
				}
				present = true
			} else {
				e = p.client.Create(name, nil).Wait()
				if e == nil {
					cmd, e := p.startAppend(name, proof)
					if e != nil {
						return e
					}
					if _, e = cmd.Wait(); e != nil {
						return e
					}
					present = true
				} else if !taggedNo(e) {
					return e
				}
			}
		}
		if present {
			selected, e := p.client.Select(name, nil).Wait()
			if e != nil {
				return e
			}
			if selected == nil || selected.UIDValidity == 0 || selected.NumMessages > 1 {
				return errFolderOwner
			}
			if selected.NumMessages == 1 {
				body, e := p.readOwnerProof()
				if e != nil {
					return e
				}
				if !bytes.Equal(body, proof) {
					return errFolderOwner
				}
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errFolderOwner
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (p *mailPipe) readOwnerProof() ([]byte, error) {
	var e error
	section := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: 1025}}
	cmd := p.client.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{UID: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{section}})
	var body []byte
	var size int64 = -1
	var count int
	for row := cmd.Next(); row != nil; row = cmd.Next() {
		count++
		for item := row.Next(); item != nil; item = row.Next() {
			switch d := item.(type) {
			case imapclient.FetchItemDataRFC822Size:
				size = d.Size
			case imapclient.FetchItemDataBodySection:
				if body != nil || d.Literal == nil || d.Literal.Size() > 1024 || !d.MatchCommand(section) {
					p.close()
					return nil, errFolderOwner
				}
				body, e = io.ReadAll(io.LimitReader(d.Literal, 1025))
				if e != nil || len(body) > 1024 {
					p.close()
					return nil, errFolderOwner
				}
			}
		}
	}
	if e := cmd.Close(); e != nil {
		return nil, e
	}
	if count != 1 || int64(len(body)) != size {
		return nil, errFolderOwner
	}
	return body, nil
}

// Both endpoints reserve a short session alias against the full 128-bit ID.
// The persistent ledger survives restarts; a collision is a failed attempt,
// never permission to select another generation's DATA folders.
func (l *IMAPLink) reserveFolderSession(id SessionID) error {
	alias := folderSession(id)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.folderSessions == nil {
		l.folderSessions = map[string]SessionID{}
	}
	if old, ok := l.folderSessions[alias]; ok && old != id {
		return errFolderOwner
	}
	if l.store != nil {
		if err := l.store.bindFolderSession(alias, id); err != nil {
			return err
		}
	}
	l.folderSessions[alias] = id
	return nil
}
func (s *retentionStore) bindFolderSession(alias string, id SessionID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrStorage
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte("mailstream-retention-v1"))
		key := []byte("folder-session/" + alias)
		if old := b.Get(key); old != nil {
			if !bytes.Equal(old, id[:]) {
				return errFolderOwner
			}
			return nil
		}
		return b.Put(key, id[:])
	})
}

// Do not accept an unknown existing alias as a fresh generation after a lost
// local ledger. At bootstrap the server learns historical short aliases; a
// known full-ID binding is reusable only for the same authenticated session.
func (l *IMAPLink) observeFolderAliases(rows []*imap.ListData) {
	if l.client {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.folderSessions == nil {
		l.folderSessions = map[string]SessionID{}
	}
	for _, row := range rows {
		alias, ok := l.compactSession(row.Mailbox)
		if !ok {
			continue
		}
		if _, known := l.folderSessions[alias]; known {
			continue
		}
		if l.store != nil {
			if id, found := l.store.folderSessionBinding(alias); found {
				l.folderSessions[alias] = id
				continue
			}
		}
		l.folderSessions[alias] = SessionID{} // occupied, full generation unknown
	}
}
func (s *retentionStore) folderSessionBinding(alias string) (id SessionID, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	_ = s.db.View(func(tx *bolt.Tx) error {
		v := tx.Bucket([]byte("mailstream-retention-v1")).Get([]byte("folder-session/" + alias))
		if len(v) == len(id) {
			copy(id[:], v)
			found = true
		}
		return nil
	})
	return
}
func bootstrapControlFolder(name string) bool {
	return strings.HasSuffix(name, "-CU-000000-0") || strings.HasSuffix(name, "-CD-000000-0")
}
