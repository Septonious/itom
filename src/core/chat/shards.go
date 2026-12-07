package chat

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"itom.local/core/mailbox"
)

// Encoded MIME is charged exactly, plus a conservative per-record allowance
// for provider-added headers. Actual RFC822.SIZE is checked before each batch.
const recordOverhead int64 = 4096

type folderLimits struct {
	records int
	bytes   int64
}

func defaultFolderLimits() folderLimits {
	return folderLimits{mailbox.ConversationMaxRecords, mailbox.ConversationMaxBytes}
}
func (l folderLimits) fits(count int, bytes int64, extraCount int, extraBytes int64) bool {
	return count >= 0 && bytes >= 0 && extraCount > 0 && extraBytes > 0 && extraCount <= l.records && extraBytes <= l.bytes && count <= l.records-extraCount && bytes <= l.bytes-extraBytes
}

// Each process owns exclusively created numbered shards. Independent client,
// admin and device processes never append to a shard claimed by someone else.
// This avoids the unavoidable check-then-APPEND race in shared IMAP folders,
// which have no atomic conditional quota operation. Closing a chat UI keeps
// this process's writer lease; after process restart a new shard is claimed.
type folderWriter struct {
	mu       sync.Mutex
	folder   string
	validity uint32
	count    int
	bytes    int64
}

var conversationWriters sync.Map

func (s *Session) prefix() string {
	k := derive(s.key[:], "ITOM/chat/v2/folder")
	return s.folder + "-" + hex.EncodeToString(k[:16])
}
func (s *Session) writer() *folderWriter {
	v, _ := conversationWriters.LoadOrStore(s.scopeFor(s.prefix())+":"+strconv.Itoa(s.cfg.Port), &folderWriter{})
	return v.(*folderWriter)
}
func (s *Session) reserveFolder(ctx context.Context, w *folderWriter, count int, bytes int64) (string, error) {
	if !s.limits.fits(0, 0, count, bytes) {
		return "", ErrChat
	}
	legacy, folders, e := s.c.ConversationShards(ctx, s.folder, s.prefix())
	_ = legacy
	if e != nil {
		return "", e
	}
	exists := false
	for _, f := range folders {
		if f == w.folder {
			exists = true
			break
		}
	}
	if exists {
		v, n, b, e := s.c.ConversationUsage(ctx, w.folder)
		if e != nil {
			w.folder = ""
			return "", e
		}
		if v == w.validity {
			w.count = max(w.count, int(n))
			w.bytes = max(w.bytes, b)
			if s.limits.fits(w.count, w.bytes, count, bytes) {
				w.count += count
				w.bytes += bytes
				return w.folder, nil
			}
		}
	}
	w.folder = ""
	number := 0
	if len(folders) > 0 {
		number, _ = strconv.Atoi(strings.TrimPrefix(folders[len(folders)-1], s.prefix()+"-"))
	}
	for retry := 0; retry < 16; retry++ {
		number++
		if number > 999999 {
			return "", ErrUnavailable
		}
		folder := fmt.Sprintf("%s-%02d", s.prefix(), number)
		claimed, v, e := s.c.CreateConversationShard(ctx, s.folder, s.prefix(), folder)
		if e != nil {
			return "", e
		}
		if !claimed {
			continue
		}
		w.folder, w.validity, w.count, w.bytes = folder, v, count, bytes
		return folder, nil
	}
	return "", ErrUnavailable
}

type cachedIndex struct {
	rev       mailbox.ConversationRevision
	ids       []uint32
	refreshed time.Time
}

func (s *Session) index(ctx context.Context, folder, subject string) (uint32, []uint32, error) {
	rev, e := s.c.ConversationRevision(ctx, folder)
	if e != nil {
		return 0, nil, e
	}
	if old, ok := s.indices[folder]; ok && old.rev == rev && time.Since(old.refreshed) < 30*time.Second {
		return rev.Validity, old.ids, nil
	}
	v, ids, e := s.c.ConversationIndex(ctx, folder, subject)
	if e != nil {
		return 0, nil, e
	}
	if v == rev.Validity {
		s.indices[folder] = cachedIndex{rev, ids, time.Now()}
	} else {
		delete(s.indices, folder)
	}
	return v, ids, nil
}

type pageBoundary struct {
	validity uint32
	before   uint64
}
type windowEntry struct {
	uid uint32
	row *record
}
type folderWindow struct {
	folder   string
	validity uint32
	ids      []uint32
	buffered []windowEntry
	boundary pageBoundary
}

func (s *Session) reconcile(folder string, v uint32, ids []uint32, subject string) {
	h := sha256.New()
	var word [4]byte
	binary.BigEndian.PutUint32(word[:], v)
	h.Write(word[:])
	for _, id := range ids {
		binary.BigEndian.PutUint32(word[:], id)
		h.Write(word[:])
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	if s.indexHashes[folder] == sum {
		return
	}
	s.indexHashes[folder] = sum
	if s.cache == nil {
		return
	}
	live := map[uint32]bool{}
	for _, id := range ids {
		live[id] = true
	}
	s.cache.Reconcile(s.scopeFor(folder), v, live, func(raw []byte) string {
		p, e := decode(s.recordKey(folder), subject, raw)
		if e != nil {
			return ""
		}
		defer clear(p)
		var m Message
		if json.Unmarshal(p, &m) != nil || !validMessage(m) {
			return ""
		}
		return m.ID
	})
}
func rowKey(folder string, uid uint32) string { return fmt.Sprintf("%s:%d", folder, uid) }
func (s *Session) decodeRow(subject string, p mailbox.Message) (record, bool) {
	plain, e := decode(s.recordKey(p.Folder), subject, p.MIME)
	if e != nil {
		return record{}, false
	}
	defer clear(plain)
	var m Message
	if json.Unmarshal(plain, &m) != nil || !validMessage(m) {
		return record{}, false
	}
	return record{m, p}, true
}

// Pull only a small bounded metadata window per shard. No attachment bodies
// enter this routine. Each shard is merged in immutable UID order, and the
// newest visible heads are chosen by authenticated message timestamps.
func (s *Session) fillWindow(ctx context.Context, w *folderWindow, previous map[string]record, subject string, limit int) error {
	if len(w.ids) == 0 || len(w.buffered) > 0 {
		return nil
	}
	n := min(limit, len(w.ids))
	ids := w.ids[len(w.ids)-n:]
	missing := []uint32{}
	found := map[uint32]record{}
	for _, id := range ids {
		if r, ok := previous[rowKey(w.folder, id)]; ok && r.physical.Validity == w.validity {
			found[id] = r
			continue
		}
		if s.cache != nil {
			if b := s.cache.Get(s.scopeFor(w.folder)+"-m", w.validity, id); b != nil {
				if r, ok := s.decodeRow(subject, mailbox.Message{Folder: w.folder, Validity: w.validity, UID: id, MIME: b}); ok {
					found[id] = r
					continue
				}
				s.cache.Remove(s.scopeFor(w.folder)+"-m", w.validity, id)
			}
		}
		missing = append(missing, id)
	}
	if len(missing) > 0 {
		rows, e := s.c.FetchExact(ctx, w.folder, w.validity, missing)
		if e != nil {
			return e
		}
		for _, p := range rows {
			if r, ok := s.decodeRow(subject, p); ok {
				found[p.UID] = r
				if s.cache != nil {
					s.cache.Put(s.scopeFor(w.folder)+"-m", w.validity, p.UID, p.MIME)
				}
			}
		}
	}
	for i := len(ids) - 1; i >= 0; i-- {
		id := ids[i]
		entry := windowEntry{uid: id}
		if r, ok := found[id]; ok {
			rr := r
			entry.row = &rr
		}
		w.buffered = append(w.buffered, entry)
	}
	return nil
}
func (w *folderWindow) consume() {
	uid := w.buffered[0].uid
	w.buffered = w.buffered[1:]
	w.ids = w.ids[:len(w.ids)-1]
	w.boundary.before = uint64(uid)
}
func (s *Session) head(ctx context.Context, w *folderWindow, previous map[string]record, subject string, limit int) (*record, error) {
	for len(w.ids) > 0 {
		if e := s.fillWindow(ctx, w, previous, subject, limit); e != nil {
			return nil, e
		}
		if w.buffered[0].row != nil {
			return w.buffered[0].row, nil
		}
		w.consume()
	}
	return nil, nil
}
func (s *Session) makeCursor(before uint32, bounds map[string]pageBoundary) uint32 {
	if id := s.nextCursor[before]; id != 0 {
		s.cursors[id] = bounds
		return id
	}
	s.cursorSeq++
	if s.cursorSeq == 0 {
		s.cursorSeq++
	}
	id := s.cursorSeq
	if len(s.cursors) >= 256 {
		for old := range s.cursors {
			if old != before {
				delete(s.cursors, old)
				for p, n := range s.nextCursor {
					if p == old || n == old {
						delete(s.nextCursor, p)
					}
				}
				break
			}
		}
	}
	s.cursors[id] = bounds
	s.nextCursor[before] = id
	return id
}
func (s *Session) sync(ctx context.Context, before uint32) (Snapshot, error) {
	if e := s.connect(ctx); e != nil {
		return Snapshot{}, e
	}
	legacy, folders, e := s.c.ConversationShards(ctx, s.folder, s.prefix())
	if e != nil {
		return Snapshot{}, e
	}
	if legacy {
		folders = append([]string{s.folder}, folders...)
	}
	prior, older := s.cursors[before]
	if before == 0 {
		older = false
	}
	if !older {
		before = 0
	}
	previous := map[string]record{}
	for _, r := range s.rows {
		previous[rowKey(r.physical.Folder, r.physical.UID)] = r
	}
	windows := []*folderWindow{}
	bounds := map[string]pageBoundary{}
	known := map[string]bool{}
	for _, folder := range folders {
		known[folder] = true
		subject := tag(s.recordKey(folder)) + "M"
		v, ids, e := s.index(ctx, folder, subject)
		if e != nil {
			return Snapshot{}, e
		}
		s.reconcile(folder, v, ids, subject)
		b := pageBoundary{validity: v, before: 1}
		if len(ids) > 0 {
			b.before = uint64(ids[len(ids)-1]) + 1
		}
		if older {
			old, ok := prior[folder]
			if !ok {
				continue
			}
			if old.validity != v {
				return Snapshot{}, mailbox.ErrChanged
			}
			b = old
			ids = ids[:sort.Search(len(ids), func(i int) bool { return uint64(ids[i]) >= b.before })]
		}
		w := &folderWindow{folder: folder, validity: v, ids: ids, boundary: b}
		windows = append(windows, w)
		bounds[folder] = b
	}
	// Clear only local cache records for folders independently observed absent.
	for f := range s.indexHashes {
		if !known[f] {
			s.reconcile(f, 0, nil, tag(s.recordKey(f))+"M")
			delete(s.indexHashes, f)
			delete(s.indices, f)
		}
	}
	out := Snapshot{Messages: []Message{}}
	newRows := map[string]record{}
	heads := make([]*record, len(windows))
	for i, w := range windows {
		heads[i], e = s.head(ctx, w, previous, tag(s.recordKey(w.folder))+"M", 1)
		if e != nil {
			return Snapshot{}, e
		}
	}
	for len(out.Messages) < PageSize {
		best := -1
		for i, r := range heads {
			if r == nil {
				continue
			}
			if best < 0 || r.message.Time > heads[best].message.Time || (r.message.Time == heads[best].message.Time && r.message.ID > heads[best].message.ID) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		r := *heads[best]
		w := windows[best]
		w.consume()
		if _, ok := newRows[r.message.ID]; !ok {
			newRows[r.message.ID] = r
			out.Messages = append(out.Messages, r.message)
		}
		if len(out.Messages) < PageSize {
			heads[best], e = s.head(ctx, w, previous, tag(s.recordKey(w.folder))+"M", 16)
			if e != nil {
				return Snapshot{}, e
			}
		}
	}
	for _, w := range windows {
		bounds[w.folder] = w.boundary
		if len(w.ids) > 0 {
			out.More = true
		}
	}
	// The merge consumes each shard from newest UID to oldest. Reverse it
	// without re-sorting equal timestamps, so same-millisecond sends retain
	// their append order and cursor boundaries cannot skip a message.
	for i, j := 0, len(out.Messages)-1; i < j; i, j = i+1, j-1 {
		out.Messages[i], out.Messages[j] = out.Messages[j], out.Messages[i]
	}

	if out.More {
		out.Next = s.makeCursor(before, bounds)
	}
	s.rows = newRows
	return out, nil
}
