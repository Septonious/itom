package mailbox

import (
	"context"
	"encoding/hex"
	imap "github.com/emersion/go-imap/v2"
	"sort"
	"strings"
)

func conversationFolder(folder string) bool {
	if !strings.HasPrefix(folder, "ITOM-CHAT-PROTECTED-") {
		return false
	}
	token := strings.TrimPrefix(folder, "ITOM-CHAT-PROTECTED-")
	b, e := hex.DecodeString(token)
	return e == nil && len(b) == 16 && token == strings.ToLower(token)
}

// ConversationIndex reads only matching opaque subject indices, never bodies.
// Bound UID expansion before materializing provider-controlled ranges.
func (c *Client) ConversationIndex(ctx context.Context, folder, subject string) (uint32, []uint32, error) {
	if !conversationFolder(folder) || len(subject) < 24 || len(subject) > 120 || strings.ContainsAny(subject, "\r\n\x00") {
		return 0, nil, ErrScope
	}
	var validity uint32
	var ids []uint32
	err := c.operation(ctx, folder, func() error {
		s, e := c.selectFolder(folder)
		if e != nil {
			return e
		}
		validity = s.UIDValidity
		result, e := c.c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: subject}}}, nil).Wait()
		if e != nil {
			return e
		}
		set, ok := result.All.(imap.UIDSet)
		if !ok {
			return ErrScope
		}
		total := uint64(0)
		for _, r := range set {
			if r.Start == 0 || r.Stop == 0 || r.Stop < r.Start {
				return ErrScope
			}
			total += uint64(r.Stop) - uint64(r.Start) + 1
			if total > 20000 {
				return ErrLimit
			}
		}
		values, ok := set.Nums()
		if !ok {
			return ErrScope
		}
		for _, uid := range values {
			ids = append(ids, uint32(uid))
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		return nil
	})
	return validity, ids, err
}

// Shared conversation folders MUST NOT use ordinary EXPUNGE fallback.
func (c *Client) DeleteConversationMessage(ctx context.Context, m Message) error {
	if !conversationFolder(m.Folder) {
		return ErrScope
	}
	if !c.c.Caps().Has(imap.CapUIDPlus) && !c.c.Caps().Has(imap.CapIMAP4rev2) {
		return ErrScope
	}
	return c.Delete(ctx, m)
}

// Inventory before CREATE avoids selecting an absent provider mailbox.
func (c *Client) EnsureConversation(ctx context.Context, folder string) error {
	if !conversationFolder(folder) {
		return ErrScope
	}
	return c.operation(ctx, folder, func() error {
		exists := func() (bool, error) {
			rows, e := c.c.List("", folder, nil).Collect()
			if e != nil {
				return false, e
			}
			if len(rows) > 1 || (len(rows) == 1 && rows[0].Mailbox != folder) {
				return false, ErrScope
			}
			return len(rows) == 1, nil
		}
		ok, e := exists()
		if e != nil {
			return e
		}
		if !ok {
			if e = c.c.Create(folder, nil).Wait(); e != nil {
				confirmed, check := exists()
				if check != nil || !confirmed {
					return e
				}
			}
		}
		_, e = c.selectFolder(folder)
		return e
	})
}
