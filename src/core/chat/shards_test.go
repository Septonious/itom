package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"itom.local/core/mailbox"
	"itom.local/core/wire"
)

func TestRC16RotationLimits(t *testing.T) {
	l := defaultFolderLimits()
	for _, x := range []struct {
		count int
		bytes int64
		n     int
		size  int64
		ok    bool
	}{
		{4999, 0, 1, 1, true}, {5000, 0, 1, 1, false}, {4935, 0, 65, 1, true}, {4936, 0, 65, 1, false},
		{0, 256<<20 - 1, 1, 1, true}, {0, 256 << 20, 1, 1, false}, {0, 249 << 20, 33, 23 << 20, false},
		{0, 0, 65, 45 << 20, true}, {0, 0, 5001, 1, false}, {0, 0, 1, 256<<20 + 1, false},
	} {
		if l.fits(x.count, x.bytes, x.n, x.size) != x.ok {
			t.Fatal(x)
		}
	}
	if MaxAttachment != 32<<20 {
		t.Fatal("wrong attachment limit")
	}
	// Verify the exact encoded size prediction, including subject-length changes.
	for _, n := range []int{1, 3, 511, chunkSize - 1, chunkSize} {
		k := Key{1}
		subject := chunkSubject(k, strings.Repeat("a", 32), 0)
		raw, e := encode(k, subject, make([]byte, n))
		if e != nil {
			t.Fatal(e)
		}
		estimate, e := mailbox.EncodedSize(n + 28)
		if e != nil || int(estimate)+len(subject)-len("ITOM") != len(raw) {
			t.Fatal(n, estimate, len(raw), e)
		}
	}
}

func TestRC16Preflight32MiBAndHistory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, roots := tlsFixture(t)
	server := wire.ID{16}
	key, _ := ConversationKey(server, "12345678", strings.Repeat("12", 32))
	a := openFixture(t, ctx, cfg, roots, server, key, "client", NewCache(t.TempDir()))
	b := openFixture(t, ctx, cfg, roots, server, key, "admin", nil)
	if e := a.Send(ctx, "first", "", "", nil); e != nil {
		t.Fatal(e)
	}
	w := a.writer()
	w.mu.Lock()
	first := w.folder
	w.bytes = (256 - 7) << 20
	w.mu.Unlock()
	// The remaining seven MiB cannot hold even the encoded 16 MiB attachment.
	sixteen := bytes.Repeat([]byte{1, 2, 3, 4}, (16<<20)/4)
	if e := a.Send(ctx, "preflight", "sixteen.bin", "application/octet-stream", sixteen); e != nil {
		t.Fatal(e)
	}
	w.mu.Lock()
	second := w.folder
	w.count = 4999
	w.mu.Unlock()
	if first == second || !strings.HasSuffix(first, "-01") || !strings.HasSuffix(second, "-02") {
		t.Fatal(first, second)
	}
	_, n, _, e := a.c.ConversationUsage(ctx, first)
	if e != nil || n != 1 {
		t.Fatal("partial write before size rotation", n, e)
	}
	// A 32 MiB file needs 64 chunk records and one manifest. The prior shard
	// has only one lifetime record slot left, so it must rotate first.
	data := bytes.Repeat([]byte{9, 8, 7, 6}, (32<<20)/4)
	if e = a.Send(ctx, "maximum", "maximum.bin", "application/octet-stream", data); e != nil {
		t.Fatal(e)
	}
	w.mu.Lock()
	third := w.folder
	w.mu.Unlock()
	if third == second || !strings.HasSuffix(third, "-03") {
		t.Fatal(third)
	}
	_, n, size, e := a.c.ConversationUsage(ctx, third)
	if e != nil || n != 65 || size <= 32<<20 || size >= 256<<20 {
		t.Fatal("physical batch accounting", n, size, e)
	}
	if e = a.Send(ctx, "too big", "too.bin", "", make([]byte, MaxAttachment+1)); !errors.Is(e, ErrChat) {
		t.Fatal("oversize accepted", e)
	}
	p, e := b.Sync(ctx, 0)
	if e != nil || len(p.Messages) != 3 {
		t.Fatal(p, e)
	}
	var file Message
	for _, m := range p.Messages {
		if m.Text == "maximum" {
			file = m
		}
	}
	if file.Size != MaxAttachment || b.rows[file.ID].physical.Folder != third {
		t.Fatal(file)
	}
	got, e := b.Attachment(ctx, file.ID)
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("32 MiB digest mismatch", e)
	}
	clear(got)
	if e = b.Delete(ctx, file.ID); e != nil {
		t.Fatal(e)
	}
	_, n, _, e = b.c.ConversationUsage(ctx, third)
	if e != nil || n != 0 {
		t.Fatal("remote chunk expunge", n, e)
	}
	_, folders, e := b.c.ConversationShards(ctx, b.folder, b.prefix())
	if e != nil || len(folders) != 3 {
		t.Fatal("empty or retired folder removed", folders, e)
	}
	p, e = a.Sync(ctx, 0)
	if e != nil || len(p.Messages) != 2 {
		t.Fatal(p, e)
	}
	t.Logf("old folder one record retained; 32 MiB stored as %d bytes in 65 records; all 3 numbered folders retained", size)
}

func TestRC16ConcurrentClaimAndLegacyPagination(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, roots := tlsFixture(t)
	server := wire.ID{17}
	key, _ := ConversationKey(server, "12345678", strings.Repeat("34", 32))
	a := openFixture(t, ctx, cfg, roots, server, key, "client", nil)
	b := openFixture(t, ctx, cfg, roots, server, key, "admin", nil)
	var wg sync.WaitGroup
	var f [2]string
	var err [2]error
	// Simulate two independent process-local writers; each calls the actual
	// provider CREATE transaction. A lost race cannot adopt the winner's folder.
	for i, s := range []*Session{a, b} {
		wg.Add(1)
		go func(i int, s *Session) {
			defer wg.Done()
			f[i], err[i] = s.reserveFolder(ctx, &folderWriter{}, 1, 8192)
		}(i, s)
	}
	wg.Wait()
	if err[0] != nil || err[1] != nil || f[0] == f[1] {
		t.Fatal(f, err)
	}
	// Populate three distinct physical folders with UID collisions and mixed
	// timestamps, including pre-RC16 records. Older-page cursors cannot lose
	// records at a segment boundary. All data uses genuine encrypted MIME.
	want := map[string]bool{}
	for i := 0; i < 221; i++ {
		folder := a.folder
		if i%3 != 0 {
			folder = f[i%3-1]
		}
		k := a.recordKey(folder)
		m := Message{ID: fmt.Sprintf("%032x", i+1), Sender: "client", Text: fmt.Sprintf("record %d", i), Time: int64(1000 + i)}
		plain, _ := json.Marshal(m)
		raw, e := encode(k, tag(k)+"M", plain)
		if e != nil {
			t.Fatal(e)
		}
		if _, _, e = a.c.ConversationShards(ctx, a.folder, a.prefix()); e != nil {
			t.Fatal(e)
		}
		if e = a.c.Append(ctx, folder, raw); e != nil {
			t.Fatal(e)
		}
		want[m.ID] = true
	}
	var before uint32
	seen := map[string]bool{}
	last := int64(1000000)
	pages := 0
	for {
		p, e := b.Sync(ctx, before)
		if e != nil {
			t.Fatal(e)
		}
		pages++
		for i := len(p.Messages) - 1; i >= 0; i-- {
			m := p.Messages[i]
			if seen[m.ID] || !want[m.ID] || m.Time >= last {
				t.Fatal("duplicate, missing or unordered page", m)
			}
			seen[m.ID] = true
			last = m.Time
		}
		if !p.More {
			break
		}
		if p.Next == 0 || pages > 4 {
			t.Fatal("bad cursor", p.Next)
		}
		before = p.Next
	}
	if len(seen) != len(want) || pages != 3 {
		t.Fatal("pagination lost records", len(seen), pages)
	}
	// Another conversation cannot discover or decrypt any of these shards.
	other, _ := ConversationKey(server, "12345679", strings.Repeat("35", 32))
	c := openFixture(t, ctx, cfg, roots, server, other, "client", nil)
	p, e := c.Sync(ctx, 0)
	if e != nil || len(p.Messages) != 0 {
		t.Fatal("cross-user history", p, e)
	}
	if e = c.Send(ctx, "other user", "", "", nil); e != nil {
		t.Fatal(e)
	}
	_, cf, e := c.c.ConversationShards(ctx, c.folder, c.prefix())
	if e != nil || len(cf) != 1 || cf[0] == f[0] || cf[0] == f[1] {
		t.Fatal("conversation alias", cf, e)
	}
	t.Log("concurrent CREATE claims distinct, 221 messages across three folders, isolated second user")
}

func TestRC16Physical5000RecordBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, roots := tlsFixture(t)
	server := wire.ID{18}
	key, _ := ConversationKey(server, "12345678", strings.Repeat("45", 32))
	a := openFixture(t, ctx, cfg, roots, server, key, "client", nil)
	w := a.writer()
	w.mu.Lock()
	folder, e := a.reserveFolder(ctx, w, 1, 8192)
	w.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	// Deliberately seed the actual provider, not the writer's local counters.
	// Exact provider count/RFC822.SIZE must win over the lower local charge.
	k := a.recordKey(folder)
	plain, _ := json.Marshal(Message{ID: strings.Repeat("b", 32), Sender: "client", Text: "fixture", Time: 1})
	raw, e := encode(k, tag(k)+"M", plain)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 4999; i++ {
		if e = a.c.Append(ctx, folder, raw); e != nil {
			t.Fatalf("seed %d: %v", i, e)
		}
	}
	if e = a.Send(ctx, "last record", "", "", nil); e != nil {
		t.Fatal(e)
	}
	w.mu.Lock()
	same := w.folder
	w.mu.Unlock()
	if same != folder {
		t.Fatal("rotated before 5000th record", same, folder)
	}
	_, count, _, e := a.c.ConversationUsage(ctx, folder)
	if e != nil || count != 5000 {
		t.Fatal(count, e)
	}
	if e = a.Send(ctx, "next folder", "", "", nil); e != nil {
		t.Fatal(e)
	}
	w.mu.Lock()
	next := w.folder
	w.mu.Unlock()
	if next == folder || !strings.HasSuffix(next, "-02") {
		t.Fatal(next)
	}
	_, count, _, e = a.c.ConversationUsage(ctx, folder)
	if e != nil || count != 5000 {
		t.Fatal("sealed history mutated", count, e)
	}
	_, count, _, e = a.c.ConversationUsage(ctx, next)
	if e != nil || count != 1 {
		t.Fatal("next count", count, e)
	}
	// The ordinary transport PurgeFolder helper must also refuse protected data.
	if _, e = a.c.PurgeFolder(ctx, folder, 0); !errors.Is(e, mailbox.ErrScope) {
		t.Fatal("generic purge was not blocked", e)
	}
	t.Log("actual 5000 physical records remain untouched; 5001st starts next segment")
}

func TestRC16LegacyRosterReadOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, roots := tlsFixture(t)
	server := wire.ID{19}
	key, _ := ConversationKey(server, "12345678", strings.Repeat("56", 32))
	other, _ := ConversationKey(server, "12345679", strings.Repeat("57", 32))
	a := openFixture(t, ctx, cfg, roots, server, key, "admin", nil)
	r := Roster{Admin: "12345678", Peers: []Peer{{ID: "12345679", Name: "Old", Key: other}}}
	p, _ := json.Marshal(r)
	rk := rosterKey(key)
	raw, e := encode(rk, tag(rk)+"R", p)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.c.Append(ctx, a.folder, raw); e != nil {
		t.Fatal(e)
	}
	peers, e := a.LoadRoster(ctx, r.Admin)
	if e != nil || len(peers) != 1 || peers[0].Name != "Old" {
		t.Fatal(peers, e)
	}
	r.Peers[0].Name = "New"
	if e = a.publishRoster(ctx, r); e != nil {
		t.Fatal(e)
	}
	peers, e = a.LoadRoster(ctx, r.Admin)
	if e != nil || len(peers) != 1 || peers[0].Name != "New" {
		t.Fatal(peers, e)
	}
	_, n, _, e := a.c.ConversationUsage(ctx, a.folder)
	if e != nil || n != 1 {
		t.Fatal("legacy folder changed", n, e)
	}
	f, exists, e := a.c.ConversationRoster(ctx, a.folder, false)
	if e != nil || !exists {
		t.Fatal(f, e)
	}
	_, n, _, e = a.c.ConversationUsage(ctx, f)
	if e != nil || n != 1 {
		t.Fatal("roster not separated", n, e)
	}
}

func TestRC16ProviderBytesAndIndexInvalidation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, roots := tlsFixture(t)
	server := wire.ID{20}
	key, _ := ConversationKey(server, "12345678", strings.Repeat("67", 32))
	a := openFixture(t, ctx, cfg, roots, server, key, "client", nil)
	b := openFixture(t, ctx, cfg, roots, server, key, "admin", nil)
	a.limits = folderLimits{records: 5000, bytes: 2 << 20}
	w := a.writer()
	w.mu.Lock()
	folder, e := a.reserveFolder(ctx, w, 1, 8192)
	w.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	// Actual provider-stored body is much larger than the local charge. The
	// physical byte query must cause rotation before any attachment chunks.
	raw, e := encode(a.recordKey(folder), tag(a.recordKey(folder))+"A", make([]byte, 950<<10))
	if e != nil {
		t.Fatal(e)
	}
	if e = a.c.Append(ctx, folder, raw); e != nil {
		t.Fatal(e)
	}
	_, count, size, e := a.c.ConversationUsage(ctx, folder)
	if e != nil || count != 1 || size != int64(len(raw)) {
		t.Fatal(count, size, e)
	}
	if e = a.Send(ctx, "new", "payload.bin", "application/octet-stream", make([]byte, 600<<10)); e != nil {
		t.Fatal(e)
	}
	w.mu.Lock()
	next := w.folder
	w.mu.Unlock()
	if next == folder {
		t.Fatal("ignored provider bytes")
	}
	_, count, _, e = a.c.ConversationUsage(ctx, folder)
	if e != nil || count != 1 {
		t.Fatal("partial write", count, e)
	}
	snap, e := b.Sync(ctx, 0)
	if e != nil || len(snap.Messages) != 1 {
		t.Fatal(snap, e)
	}
	// Remote APPEND and EXPUNGE invalidate the cached index.
	if e = a.Send(ctx, "replacement", "", "", nil); e != nil {
		t.Fatal(e)
	}
	p, e := a.Sync(ctx, 0)
	if e != nil || len(p.Messages) != 2 {
		t.Fatal(p, e)
	}
	for _, m := range p.Messages {
		if m.Text == "new" {
			if e = a.Delete(ctx, m.ID); e != nil {
				t.Fatal(e)
			}
		}
	}
	snap, e = b.Sync(ctx, 0)
	if e != nil || len(snap.Messages) != 1 || snap.Messages[0].Text != "replacement" {
		t.Fatal("stale cached index", snap, e)
	}
	t.Log("physical RFC822.SIZE forces pre-rotation; cached index observes remote changes")
}
