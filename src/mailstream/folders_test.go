package mailstream

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestCompactFolderNamesAndOwnership(t *testing.T) {
	client := &IMAPLink{identity: "compact-folders", client: true}
	server := &IMAPLink{identity: client.identity}
	current, old := SessionID{1}, SessionID{2}
	// This token contains '-' in base64url: parsing must use fixed widths.
	old[0], old[1], old[2] = 251, 239, 190
	for _, out := range []bool{false, true} {
		control := client.controlFolder(out)
		if len(control) != 16 || !strings.HasPrefix(control, client.folderPrefix()+"-") || control != server.controlFolder(!out) {
			t.Fatal("control namespace mismatch", control)
		}
		if client.obsoleteFolder(control, current) {
			t.Fatal("control classified as historical DATA")
		}
		for slot := uint32(0); slot < dataSlots; slot++ {
			name := client.segmentFolder(old, out, slot)
			if len(name) != 16 || name != server.segmentFolder(old, !out, slot) || !client.obsoleteFolder(name, current) {
				t.Fatal("DATA name mismatch", name)
			}
			if client.obsoleteFolder(client.segmentFolder(current, out, slot), current) {
				t.Fatal("current DATA classified as historical")
			}
		}
	}
	base := client.dataFolder(old, true)
	for _, name := range []string{base + "-40", base + "-zz", base + "-00000000", base + "-00-extra", "itom3-" + base, (&IMAPLink{identity: "foreign", client: true}).segmentFolder(old, true, 0), client.segmentFolder(SessionID{}, true, 0)} {
		if client.obsoleteFolder(name, current) {
			t.Fatal("unowned/malformed name accepted", name)
		}
	}
	other := old
	other[15]++
	if client.segmentFolder(old, true, 0) == client.segmentFolder(other, true, 0) {
		t.Fatal("session token was truncated")
	}
}

func TestCompactCapacityStoreSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	account := MailAccount{Host: "imap.example.org", Port: 993, Username: "account"}
	store, err := openRetention(dir, "compact-store", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.put(retentionKey(account), 4096); err != nil {
		t.Fatal(err)
	}
	if err = store.close(); err != nil {
		t.Fatal(err)
	}
	store, err = openRetention(dir, "compact-store", true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	if debt, err := store.load(retentionKey(account)); err != nil || debt != 4096 {
		t.Fatal("new layout lost its durable charge", debt, err)
	}
}

func seedNamespace(t *testing.T, p *mailPipe, id string) {
	t.Helper()
	if err := (&IMAPLink{identity: id}).bindFolderNamespace(context.Background(), p, false); err != nil {
		t.Fatal(err)
	}
}
func TestRC15NamespaceCollision(t *testing.T) {
	accounts, _ := applicationMailServer(t, true, false)
	p, err := openMailPipe(context.Background(), accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	seen := map[string]string{}
	var a, b string
	for i := 0; i < 100000; i++ {
		id := fmt.Sprintf("collision-%d", i)
		alias := (&IMAPLink{identity: id}).folderPrefix()
		if prev, ok := seen[alias]; ok {
			a, b = prev, id
			break
		}
		seen[alias] = id
	}
	if a == "" {
		t.Fatal("fixture collision not found")
	}
	seedNamespace(t, p, a)
	if err := (&IMAPLink{identity: b}).bindFolderNamespace(context.Background(), p, false); err != errFolderOwner {
		t.Fatalf("collision accepted: %v", err)
	}
	seedNamespace(t, p, a)
	link := &IMAPLink{identity: a}
	id := SessionID{1}
	if err := link.bindSessionNamespace(context.Background(), p, id); err != nil {
		t.Fatal(err)
	}
	// Force an existing alias owner with a different full ID; no adoption.
	name := link.folderPrefix() + "-SU-" + folderSession(id) + "-0"
	if err := bindOwner(context.Background(), p, name, link.folderPrefix()+"-*-"+folderSession(id)+"-*", []byte("different"), true); err != errFolderOwner {
		t.Fatalf("remote session collision accepted: %v", err)
	}
	store, err := openRetention(t.TempDir(), a, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	if err = store.bindFolderSession("000001", SessionID{1}); err != nil {
		t.Fatal(err)
	}
	if err = store.bindFolderSession("000001", SessionID{2}); err != errFolderOwner {
		t.Fatalf("session collision accepted: %v", err)
	}
}
