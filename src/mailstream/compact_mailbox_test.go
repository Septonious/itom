package mailstream

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

func compactRegistry(t *testing.T, path string) *v160.Registry {
	t.Helper()
	r, err := v160.OpenRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterUser("a7K9"); err != nil && !errors.Is(err, v160.ErrConflict) {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func compactOwner(t *testing.T, ctx context.Context, cfg MailAccount, r *v160.Registry, client bool) *compactMailbox {
	t.Helper()
	m, err := openCompactMailbox(ctx, cfg, r, client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	return m
}

func compactMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func compactLease(t *testing.T, r *v160.Registry, id v160.SessionID) v160.Lease {
	t.Helper()
	l, err := r.Begin(v160.Key{User: "a7K9", Session: id})
	compactMust(t, err)
	compactMust(t, r.Activate(l))
	return l
}

func TestRC5CompactOwnedProviderCapsAndSessionCleanup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	m := compactOwner(t, ctx, accounts[0], r, true)
	a, b := compactLease(t, r, 1), compactLease(t, r, 2)
	data, err := m.create(ctx, a, v160.DataUp, 0)
	compactMust(t, err)
	control, err := m.create(ctx, a, v160.ControlUp, 63)
	compactMust(t, err)
	other, err := m.create(ctx, b, v160.DataUp, 0)
	compactMust(t, err)
	body := bytes.Repeat([]byte{0x37}, 16)
	batch := func(fl v160.FolderLease, n int, recovery bool) {
		for n > 0 {
			count := min(n, maxContainerPackets)
			bodies := make([][]byte, count)
			for i := range bodies {
				bodies[i] = body
			}
			_, err := m.publish(ctx, fl, bodies, recovery)
			compactMust(t, err)
			n -= count
		}
	}
	verify := func(fl v160.FolderLease, n int) {
		u, err := r.Usage(fl)
		compactMust(t, err)
		name, _ := fl.Folder.Name()
		st, err := m.status(name)
		compactMust(t, err)
		if u.Messages != n || u.Confirmed != n || u.Bytes != n*len(encodeMail(body)) || *st.NumMessages != uint32(n) {
			t.Fatal("durable accounting != provider inventory", u, *st.NumMessages, n)
		}
	}
	batch(data, 256, false)
	verify(data, 256)
	if _, err := m.publish(ctx, data, [][]byte{body}, true); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("DATA cap", err)
	}
	batch(control, 384, false)
	if _, err := m.publish(ctx, control, [][]byte{body}, false); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("CONTROL ordinary cap", err)
	}
	batch(control, 128, true)
	verify(control, 512)
	if _, err := m.publish(ctx, control, [][]byte{body}, true); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("CONTROL hard cap", err)
	}
	batch(other, 1, false)
	compactMust(t, retireCompactSession(ctx, r, a, map[string]*compactMailbox{m.account: m}))
	for _, fl := range []v160.FolderLease{data, control} {
		name, _ := fl.Folder.Name()
		compactMust(t, m.verifyAbsent(name))
	}
	batch(other, 1, false)
	verify(other, 2)
}

type compactNoAppendUID struct {
	imapserver.Session
	lose *atomic.Bool
}

func (s compactNoAppendUID) Append(folder string, r imap.LiteralReader, opts *imap.AppendOptions) (*imap.AppendData, error) {
	data, err := s.Session.Append(folder, r, opts)
	if err == nil && s.lose.CompareAndSwap(true, false) {
		return nil, nil // message committed, but no reliable UID proof
	}
	return data, err
}

func TestRC5CompactUnknownAppendAndUnstartedTail(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var lose atomic.Bool
	accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session {
		return compactNoAppendUID{s, &lose}
	})
	r := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	m := compactOwner(t, ctx, accounts[0], r, true)
	l := compactLease(t, r, 1)
	f, err := m.create(ctx, l, v160.DataUp, 0)
	compactMust(t, err)
	lose.Store(true)
	body := []byte("fixture message")
	res, err := m.publish(ctx, f, [][]byte{body, body, body}, false)
	if err == nil || len(res) != 1 {
		t.Fatal("ambiguous APPEND treated as complete", res, err)
	}
	u, err := r.Usage(f)
	compactMust(t, err)
	if u.Messages != 1 || u.Uncertain != 1 || u.Bytes != len(encodeMail(body)) {
		t.Fatal("uncertain append or unsent tail incorrectly accounted", u)
	}
	name, _ := f.Folder.Name()
	st, err := m.status(name)
	compactMust(t, err)
	if *st.NumMessages != 1 {
		t.Fatal("unexpected provider count", *st.NumMessages)
	}
	if err := r.CancelUnsent(res[0]); err == nil {
		t.Fatal("unknown APPEND refunded")
	}
	compactMust(t, retireCompactSession(ctx, r, l, map[string]*compactMailbox{m.account: m}))
}

func TestRC5CompactRejectsForeignCreateAndReplacedUIDValidity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	accounts, calls := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	m := compactOwner(t, ctx, accounts[0], r, true)
	foreign, err := openMailPipe(ctx, accounts[0])
	compactMust(t, err)
	defer foreign.close()
	a := compactLease(t, r, 1)
	f := v160.Folder{Key: a.Key, Type: v160.DataUp, Slot: 0}
	name, _ := f.Name()
	compactMust(t, foreign.client.Create(name, nil).Wait())
	fl, err := m.create(ctx, a, f.Type, f.Slot)
	if err == nil {
		t.Fatal("adopted foreign folder")
	}
	proof, err := r.Proof(fl)
	compactMust(t, err)
	if proof.Stage != v160.Prepared || proof.UIDValidity != 0 {
		t.Fatal("foreign folder gained ownership proof", proof)
	}
	if _, err := m.publish(ctx, fl, [][]byte{[]byte("no")}, false); err == nil {
		t.Fatal("published to foreign folder")
	}
	before := calls.delete.Load()
	if err := retireCompactSession(ctx, r, a, map[string]*compactMailbox{m.account: m}); err == nil || calls.delete.Load() != before {
		t.Fatal("foreign folder was deleted or released", err)
	}
	// A real owned slot that was externally deleted/re-created must be
	// quarantined on UIDVALIDITY mismatch, even if the new folder is empty.
	b := compactLease(t, r, 2)
	owned, err := m.create(ctx, b, v160.DataUp, 0)
	compactMust(t, err)
	name, _ = owned.Folder.Name()
	compactMust(t, foreign.client.Delete(name).Wait())
	compactMust(t, foreign.client.Create(name, nil).Wait())
	before = calls.delete.Load()
	if err := retireCompactSession(ctx, r, b, map[string]*compactMailbox{m.account: m}); err == nil || calls.delete.Load() != before {
		t.Fatal("replaced UIDVALIDITY was deleted or released", err)
	}
	if _, err := m.status(name); err != nil {
		t.Fatal("replacement not preserved", err)
	}
}

func TestRC5CompactRestartCleanupAllTouchedAccounts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	path := filepath.Join(t.TempDir(), "owner.db")
	r := compactRegistry(t, path)
	a := compactOwner(t, ctx, accounts[0], r, true)
	b := compactOwner(t, ctx, accounts[1], r, true)
	l := compactLease(t, r, 1)
	f0, err := a.create(ctx, l, v160.ControlUp, 1)
	compactMust(t, err)
	f1, err := b.create(ctx, l, v160.DataUp, 63)
	compactMust(t, err)
	_, err = b.publish(ctx, f1, [][]byte{[]byte("data")}, false)
	compactMust(t, err)
	if err := retireCompactSession(ctx, r, l, map[string]*compactMailbox{a.account: a}); err == nil {
		t.Fatal("released despite missing formerly-granted account")
	}
	remaining, err := r.OwnedFolders(l)
	compactMust(t, err)
	if len(remaining) != 1 || remaining[0].Lease != f1 {
		t.Fatal("bad durable recovery worklist", remaining, f0)
	}
	a.close()
	b.close()
	compactMust(t, r.Close())
	r = compactRegistry(t, path)
	fenced, err := r.FencedSessions()
	compactMust(t, err)
	if len(fenced) != 1 || fenced[0] != l {
		t.Fatal("lost fenced lease", fenced)
	}
	b = compactOwner(t, ctx, accounts[1], r, true)
	compactMust(t, retireCompactSession(ctx, r, l, map[string]*compactMailbox{b.account: b}))
	if _, err := r.Begin(l.Key); err != nil {
		t.Fatal("verified clean lease not reusable", err)
	}
}

func TestRC5CompactBootstrapSameUserDevices(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	serverRegistry := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	srv := compactOwner(t, ctx, accounts[0], serverRegistry, false)
	psk := bytes.Repeat([]byte{0x41}, 32)
	clients := make([]*compactCandidate, 2)
	servers := make([]*compactCandidate, 2)
	for i := range clients {
		r := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
		m := compactOwner(t, ctx, accounts[0], r, true)
		c, err := beginCompactClient(ctx, m, "a7K9", psk)
		compactMust(t, err)
		clients[i] = c
		if _, err := m.create(ctx, c.lease, v160.DataUp, 0); err == nil {
			t.Fatal("client DATA admitted before authenticated READY_ACK")
		}
	}
	if clients[0].lease.Key == clients[1].lease.Key {
		t.Fatal("random session collision")
	}
	discovered, err := srv.listCompactBootstrap(ctx, "a7K9")
	compactMust(t, err)
	if len(discovered) != 2 {
		t.Fatal("discovery did not find both devices", discovered)
	}
	var admissions atomic.Int32
	var releases atomic.Int32
	for i, c := range clients {
		if _, err := acceptCompactBootstrap(ctx, srv, c.out.Folder, bytes.Repeat([]byte{0x42}, 32)); err == nil {
			t.Fatal("wrong PSK accepted")
		}
		s, err := acceptCompactBootstrap(ctx, srv, c.out.Folder, psk)
		compactMust(t, err)
		servers[i] = s
		if _, err := acceptCompactBootstrap(ctx, srv, c.out.Folder, psk); !errors.Is(err, v160.ErrConflict) {
			t.Fatal("duplicate HELLO admitted", err)
		}
		if _, err := srv.create(ctx, s.lease, v160.DataDown, 0); err == nil {
			t.Fatal("server DATA admitted before READY")
		}
		admit := func(key v160.Key) ([]byte, func(), error) {
			if key != c.lease.Key {
				t.Fatal("wrong authenticated key", key)
			}
			admissions.Add(1)
			return []byte("grant-a"), func() { releases.Add(1) }, nil
		}
		if err := s.confirmReady(ctx, admit); !errors.Is(err, errCompactNotYetPublished) || admissions.Load() != int32(i) {
			t.Fatal("admission before key confirmation", err)
		}
		compactMust(t, c.sendReady(ctx))
		compactMust(t, s.confirmReady(ctx, admit))
		compactMust(t, c.finishReady(ctx, func(grant []byte) error {
			if string(grant) != "grant-a" {
				return v160.ErrProtocol
			}
			return nil
		}))
		if c.phase != compactActive || s.phase != compactActive {
			t.Fatal("not active")
		}
		_, err = mCreateData(ctx, c)
		compactMust(t, err)
		_, err = srv.create(ctx, s.lease, v160.DataDown, 0)
		compactMust(t, err)
	}
	// One session's cipher cannot authenticate the other session's record.
	wire, _, err := clients[0].cipher.Seal([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("device one")}})
	compactMust(t, err)
	if _, _, err := servers[1].cipher.Open(wire); err == nil {
		t.Fatal("cross-device ciphertext accepted")
	}
	frames, _, err := servers[0].cipher.Open(wire)
	compactMust(t, err)
	if len(frames) != 1 || string(frames[0].Payload) != "device one" || len(wire)-v160.RecordOverhead > 32 {
		t.Fatal("bad compact record", frames, len(wire))
	}
	compactMust(t, servers[0].fail(nil))
	compactMust(t, retireCompactSession(ctx, serverRegistry, servers[0].lease, map[string]*compactMailbox{srv.account: srv}))
	if releases.Load() != 1 || admissions.Load() != 2 {
		t.Fatal("incorrect resource lifetime", releases.Load(), admissions.Load())
	}
	// The second device still owns its independent server control slot.
	_, err = srv.publish(ctx, servers[1].out, [][]byte{[]byte("still active")}, false)
	compactMust(t, err)
}

func mCreateData(ctx context.Context, c *compactCandidate) (v160.FolderLease, error) {
	return c.owner.create(ctx, c.lease, v160.DataUp, 0)
}
