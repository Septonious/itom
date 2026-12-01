package mailstream

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"itom.local/mailstream/v160"
)

// Exercise the compact ledger against actual TLS IMAP commands. This does
// not yet switch the production carrier; it checks the adapter's invariants.
func TestV160ProviderLedgerLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	p, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	reader, err := openMailPipe(ctx, accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	r, err := v160.OpenRegistry(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.RegisterUser("a7K9"))
	a, err := r.Begin(v160.Key{User: "a7K9", Session: 1})
	must(err)
	b, err := r.Begin(v160.Key{User: "a7K9", Session: 2})
	must(err)
	must(r.Activate(a))
	must(r.Activate(b))
	prepare := func(l v160.Lease, typ v160.Traffic) v160.FolderLease {
		f := v160.Folder{Key: l.Key, Type: typ, Slot: 0}
		fl, err := r.Prepare(l, accounts[0].ID, f)
		must(err)
		name, err := f.Name()
		must(err)
		must(p.client.Create(name, nil).Wait())
		if err := p.client.Create(name, nil).Wait(); err == nil {
			t.Fatal("duplicate CREATE accepted")
		}
		selected, err := reader.client.Select(name, nil).Wait()
		must(err)
		must(r.ConfirmCreated(fl, selected.UIDValidity, int(selected.NumMessages)))
		return fl
	}
	body := []byte("Subject: fixture\r\n\r\nfixture-only\r\n")
	publish := func(fl v160.FolderLease, n int, recovery bool) {
		sizes := make([]int, n)
		for i := range sizes {
			sizes[i] = len(body)
		}
		rs, err := r.Reserve(fl, sizes, recovery)
		must(err)
		name, err := fl.Folder.Name()
		must(err)
		for _, res := range rs {
			cmd, err := p.startAppend(name, body)
			must(err)
			data, err := cmd.Wait()
			must(err)
			if data == nil {
				t.Fatal("missing APPENDUID")
			}
			must(r.ConfirmAppend(res, data.UIDValidity, uint32(data.UID)))
		}
	}
	count := func(fl v160.FolderLease, want int) {
		name, err := fl.Folder.Name()
		must(err)
		st, err := p.client.Status(name, &imap.StatusOptions{NumMessages: true, UIDValidity: true}).Wait()
		must(err)
		if st.NumMessages == nil || int(*st.NumMessages) != want {
			t.Fatalf("provider count for %s: %v, want %d", name, st.NumMessages, want)
		}
		u, err := r.Usage(fl)
		must(err)
		if u.Messages != want {
			t.Fatal(u)
		}
	}
	data := prepare(a, v160.DataUp)
	control := prepare(a, v160.ControlUp)
	other := prepare(b, v160.DataUp)
	publish(data, 256, false)
	count(data, 256)
	if _, err := r.Reserve(data, []int{len(body)}, true); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("DATA cap", err)
	}
	publish(control, 384, false)
	count(control, 384)
	if _, err := r.Reserve(control, []int{len(body)}, false); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("ordinary CONTROL cap", err)
	}
	publish(control, 128, true)
	count(control, 512)
	if _, err := r.Reserve(control, []int{len(body)}, true); !errors.Is(err, v160.ErrCapacity) {
		t.Fatal("hard CONTROL cap", err)
	}
	publish(other, 1, false)
	count(other, 1)
	// Only the first session is fenced and cleaned. The second remains writable.
	must(r.Fence(a))
	for _, fl := range []v160.FolderLease{data, control} {
		must(r.Seal(fl, true))
		name, err := fl.Folder.Name()
		must(err)
		must(p.client.Delete(name).Wait())
		found, err := p.client.List("", name, nil).Collect()
		must(err)
		if len(found) != 0 {
			t.Fatal("folder still listed")
		}
		must(r.VerifyDeleted(fl, true))
	}
	must(r.Release(a))
	publish(other, 1, false)
	count(other, 2)
}
