package mailbox

import (
	"context"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const ConversationMaxRecords = 5000
const ConversationMaxBytes int64 = 256 << 20
const maxConversationShards = 2048
const conversationRootPrefix = "ITOM-CHAT-PROTECTED-"

func validConversationToken(token string) bool {
	b, e := hex.DecodeString(token)
	return e == nil && len(b) == 16 && token == strings.ToLower(token)
}
func conversationRoot(folder string) bool {
	return strings.HasPrefix(folder, conversationRootPrefix) && validConversationToken(strings.TrimPrefix(folder, conversationRootPrefix))
}
func conversationShardPrefix(root, prefix string) bool {
	return conversationRoot(root) && strings.HasPrefix(prefix, root+"-") && validConversationToken(strings.TrimPrefix(prefix, root+"-"))
}
func conversationShardNumber(prefix, folder string) (int, bool) {
	if !strings.HasPrefix(folder, prefix+"-") {
		return 0, false
	}
	n := strings.TrimPrefix(folder, prefix+"-")
	v, e := strconv.Atoi(n)
	return v, e == nil && v > 0 && v <= 999999 && fmt.Sprintf("%02d", v) == n
}
func conversationFolder(folder string) bool {
	if conversationRoot(folder) {
		return true
	}
	if len(folder) < len(conversationRootPrefix)+32 {
		return false
	}
	root := folder[:len(conversationRootPrefix)+32]
	if !conversationRoot(root) {
		return false
	}
	if folder == root+"-ROSTER" {
		return true
	}
	if len(folder) <= len(root)+33 {
		return false
	}
	prefix := folder[:len(root)+33]
	if !conversationShardPrefix(root, prefix) {
		return false
	}
	_, ok := conversationShardNumber(prefix, folder)
	return ok
}

// Legacy root discovery is exact and never enumerates conversation shards.
func (c *Client) LegacyConversationExists(ctx context.Context, root string) (exists bool, err error) {
	if !conversationRoot(root) {
		return false, ErrScope
	}
	err = c.operation(ctx, root, func() error {
		rows, e := c.c.List("", root, nil).Collect()
		if e != nil {
			return e
		}
		if len(rows) > 1 || (len(rows) == 1 && rows[0].Mailbox != root) {
			return ErrScope
		}
		exists = len(rows) == 1
		return nil
	})
	return
}

// Cheap selected-chat index freshness check. UIDNEXT detects append+delete
// even when the live count is unchanged; UIDVALIDITY fences replacements.
type ConversationRevision struct{ Validity, Next, Count uint32 }

func (c *Client) ConversationRevision(ctx context.Context, folder string) (rev ConversationRevision, err error) {
	if !conversationFolder(folder) {
		return rev, ErrScope
	}
	err = c.operation(ctx, folder, func() error {
		st, e := c.c.Status(folder, &imap.StatusOptions{UIDValidity: true, UIDNext: true, NumMessages: true}).Wait()
		if e != nil {
			return e
		}
		if st == nil || st.UIDValidity == 0 || st.UIDNext == 0 || st.NumMessages == nil {
			return ErrScope
		}
		rev = ConversationRevision{st.UIDValidity, uint32(st.UIDNext), *st.NumMessages}
		return nil
	})
	return
}

// Discover only the selected conversation's opaque prefix and the exact legacy
// root. No bodies or unrelated conversation folder names are requested.
// Authorizations are scoped to this Client; session code never adopts a shard
// for writing merely because its name appears in LIST.
func (c *Client) ConversationShards(ctx context.Context, root, prefix string) (legacy bool, folders []string, err error) {
	if !conversationShardPrefix(root, prefix) {
		return false, nil, ErrScope
	}
	err = c.operation(ctx, root, func() error {
		exact, e := c.c.List("", root, nil).Collect()
		if e != nil {
			return e
		}
		if len(exact) > 1 || (len(exact) == 1 && exact[0].Mailbox != root) {
			return ErrScope
		}
		legacy = len(exact) == 1
		cmd := c.c.List("", prefix+"-*", nil)
		seen := map[string]bool{}
		for n := 0; ; n++ {
			row := cmd.Next()
			if row == nil {
				break
			}
			if n >= maxConversationShards {
				c.conn.Close()
				return ErrLimit
			}
			if _, ok := conversationShardNumber(prefix, row.Mailbox); !ok || seen[row.Mailbox] {
				c.conn.Close()
				return ErrScope
			}
			seen[row.Mailbox] = true
			folders = append(folders, row.Mailbox)
		}
		if e = cmd.Close(); e != nil {
			return e
		}
		sort.Slice(folders, func(i, j int) bool {
			a, _ := conversationShardNumber(prefix, folders[i])
			b, _ := conversationShardNumber(prefix, folders[j])
			return a < b
		})
		for _, folder := range folders {
			c.folders[folder] = true
		}
		return nil
	})
	return
}

// Claim a new empty numbered mailbox. CREATE is the exclusive-writer claim:
// a pre-existing name or ambiguous CREATE is NEVER adopted, even if empty.
// Concurrent participants may claim different segments and read both.
func (c *Client) CreateConversationShard(ctx context.Context, root, prefix, folder string) (claimed bool, validity uint32, err error) {
	if !conversationShardPrefix(root, prefix) {
		return false, 0, ErrScope
	}
	if _, ok := conversationShardNumber(prefix, folder); !ok {
		return false, 0, ErrScope
	}
	err = c.operation(ctx, root, func() error {
		existing, e := c.c.List("", folder, nil).Collect()
		if e != nil {
			return e
		}
		if len(existing) > 0 {
			if len(existing) == 1 && existing[0].Mailbox == folder {
				return nil
			}
			return ErrScope
		}
		if e := c.c.Create(folder, nil).Wait(); e != nil {
			rows, check := c.c.List("", folder, nil).Collect()
			if check == nil && len(rows) == 1 && rows[0].Mailbox == folder {
				return nil
			}
			return e
		}
		c.folders[folder] = true
		sel, e := c.selectFolder(folder)
		if e != nil {
			return e
		}
		if sel.NumMessages != 0 {
			return ErrScope
		}
		validity = sel.UIDValidity
		claimed = true
		return nil
	})
	return
}

// Roster metadata gets its own protected mailbox. Only this exact name can be
// authorized through this operation; regular messages never append to it.
func (c *Client) ConversationRoster(ctx context.Context, root string, create bool) (folder string, exists bool, err error) {
	if !conversationRoot(root) {
		return "", false, ErrScope
	}
	folder = root + "-ROSTER"
	err = c.operation(ctx, root, func() error {
		rows, e := c.c.List("", folder, nil).Collect()
		if e != nil {
			return e
		}
		if len(rows) > 1 || (len(rows) == 1 && rows[0].Mailbox != folder) {
			return ErrScope
		}
		exists = len(rows) == 1
		if !exists && create {
			if e = c.c.Create(folder, nil).Wait(); e != nil {
				rows, e = c.c.List("", folder, nil).Collect()
				if e != nil || len(rows) != 1 || rows[0].Mailbox != folder {
					return ErrScope
				}
			}
			exists = true
		}
		if exists {
			c.folders[folder] = true
		}
		return nil
	})
	return
}

// Exact live count and encoded size, WITHOUT fetching a message body. On a
// provider without STATUS=SIZE, RFC822.SIZE is a bounded metadata-only scan.
// A full folder needs no byte scan because the caller must rotate anyway.
func (c *Client) ConversationUsage(ctx context.Context, folder string) (validity uint32, count uint32, size int64, err error) {
	if !conversationFolder(folder) {
		return 0, 0, 0, ErrScope
	}
	err = c.operation(ctx, folder, func() error {
		sel, e := c.selectFolder(folder)
		if e != nil {
			return e
		}
		validity, count = sel.UIDValidity, sel.NumMessages
		if count >= ConversationMaxRecords {
			size = math.MaxInt64
			return nil
		}
		if count == 0 {
			return nil
		}
		if c.c.Caps().Has(imap.CapStatusSize) || c.c.Caps().Has(imap.CapIMAP4rev2) {
			st, e := c.c.Status(folder, &imap.StatusOptions{UIDValidity: true, NumMessages: true, Size: true}).Wait()
			if e != nil {
				return e
			}
			if st == nil || st.UIDValidity != validity || st.NumMessages == nil || *st.NumMessages != count || st.Size == nil || *st.Size < 0 {
				return ErrChanged
			}
			size = *st.Size
			return nil
		}
		cmd := c.c.Fetch(imap.UIDSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{UID: true, RFC822Size: true})
		seen := map[imap.UID]bool{}
		for row := cmd.Next(); row != nil; row = cmd.Next() {
			if len(seen) >= int(count) {
				c.conn.Close()
				return ErrChanged
			}
			var uid imap.UID
			var n int64
			for item := row.Next(); item != nil; item = row.Next() {
				switch x := item.(type) {
				case imapclient.FetchItemDataUID:
					uid = x.UID
				case imapclient.FetchItemDataRFC822Size:
					n = x.Size
				}
			}
			if uid == 0 || seen[uid] || n <= 0 || n > math.MaxInt64-size {
				c.conn.Close()
				return ErrScope
			}
			seen[uid] = true
			size += n
		}
		if e = cmd.Close(); e != nil {
			return e
		}
		if len(seen) != int(count) {
			return ErrChanged
		}
		return nil
	})
	return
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
