package chat

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"itom.local/core/mailbox"
	"itom.local/core/wire"
)

func TestRC15EncryptedRecords(t *testing.T) {
	server := wire.ID{1}
	key, e := ConversationKey(server, "12345678", strings.Repeat("12", 32))
	if e != nil {
		t.Fatal(e)
	}
	other, _ := ConversationKey(server, "12345679", strings.Repeat("12", 32))
	otherServer, _ := ConversationKey(wire.ID{2}, "12345678", strings.Repeat("12", 32))
	if key == other || key == otherServer {
		t.Fatal("scope collision")
	}
	p := []byte("&cПривет **世界** 🚀")
	subject := tag(key) + "M"
	raw, e := encode(key, subject, p)
	if e != nil || bytes.Contains(raw, p) {
		t.Fatal("not encrypted", e)
	}
	second, e := encode(key, subject, p)
	if e != nil || bytes.Equal(raw, second) {
		t.Fatal("nonce reused")
	}
	got, e := decode(key, subject, raw)
	if e != nil || !bytes.Equal(got, p) {
		t.Fatal(e)
	}
	if _, e = decode(other, subject, raw); e == nil {
		t.Fatal("cross-user disclosure")
	}
	if _, e = decode(key, subject+"A", raw); e == nil {
		t.Fatal("subject rebinding")
	}
	b, e := mailbox.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	b[len(b)-1] ^= 1
	if _, e = unseal(key, subject, b); e == nil {
		t.Fatal("tampering accepted")
	}
}
func TestRC15CacheLRU(t *testing.T) {
	c := NewCache(t.TempDir())
	c.limit = 12
	scope := strings.Repeat("a", 64) + "-m"
	c.Put(scope, 1, 1, []byte("123456"))
	time.Sleep(2 * time.Millisecond)
	c.Put(scope, 1, 2, []byte("654321"))
	if c.Get(scope, 1, 1) == nil {
		t.Fatal("cache miss")
	}
	time.Sleep(2 * time.Millisecond)
	c.Put(scope, 1, 3, []byte("111111"))
	if c.Get(scope, 1, 2) != nil || c.Get(scope, 1, 1) == nil || c.Get(scope, 1, 3) == nil {
		t.Fatal("LRU not enforced")
	}
}
func tlsFixture(t *testing.T) (mailbox.Config, *x509.CertPool) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	parsed, e := x509.ParseCertificate(der)
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	ln, e := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if e != nil {
		t.Fatal(e)
	}
	backend := imapmemserver.New()
	user := imapmemserver.NewUser("fixture", "fixture-password")
	backend.AddUser(user)
	if e = user.Create("INBOX", nil); e != nil {
		t.Fatal(e)
	}
	srv := imapserver.New(&imapserver.Options{Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}}, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return backend.NewSession(), nil, nil
	}})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	t.Cleanup(func() { srv.Close(); <-done })
	return mailbox.Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLS: "tls", Username: "fixture", Password: "fixture-password"}, roots
}
func openFixture(t *testing.T, ctx context.Context, cfg mailbox.Config, roots *x509.CertPool, server wire.ID, key Key, role string, cache *Cache) *Session {
	t.Helper()
	s, e := New(cfg, server, key, role, nil, cache)
	if e != nil {
		t.Fatal(e)
	}
	s.c, e = mailbox.DialWithRoots(ctx, cfg, []string{s.folder}, roots)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.c.EnsureConversation(ctx, s.folder); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s
}
func TestRC15ConversationTLS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, roots := tlsFixture(t)
	server := wire.ID{7}
	key, _ := ConversationKey(server, "12345678", strings.Repeat("22", 32))
	other, _ := ConversationKey(server, "12345679", strings.Repeat("33", 32))
	admin := openFixture(t, ctx, cfg, roots, server, key, "admin", nil)
	cache := NewCache(t.TempDir())
	client := openFixture(t, ctx, cfg, roots, server, key, "client", cache)
	stranger := openFixture(t, ctx, cfg, roots, server, other, "client", nil)
	if first, e := client.Sync(ctx, 0); e != nil || len(first.Messages) != 0 {
		t.Fatal("empty sync", first, e)
	}
	text := "&cПривет, **世界** 🚀"
	if e := admin.Send(ctx, text, "", "", nil); e != nil {
		t.Fatal(e)
	}
	data := bytes.Repeat([]byte{7, 9, 42, 255}, 150000)
	if e := client.Send(ctx, "file", "test.bin", "application/octet-stream", data); e != nil {
		t.Fatal(e)
	}
	snap, e := client.Sync(ctx, 0)
	if e != nil || len(snap.Messages) != 2 || snap.Messages[0].Text != text || snap.Messages[1].Sender != "client" {
		t.Fatal("sync", snap, e)
	}
	if ss, e := stranger.Sync(ctx, 0); e != nil || len(ss.Messages) != 0 {
		t.Fatal("cross-user read", ss, e)
	}
	entries, e := os.ReadDir(cache.dir)
	if e != nil || len(entries) != 2 {
		t.Fatalf("attachment preloaded or missing metadata cache: %v %v", entries, e)
	}
	for _, f := range entries {
		b, e := os.ReadFile(filepath.Join(cache.dir, f.Name()))
		if e != nil || bytes.Contains(b, []byte(text)) {
			t.Fatal("plaintext cache", e)
		}
	}
	id := snap.Messages[1].ID
	shard := client.rows[id].physical.Folder
	if shard == client.folder {
		t.Fatal("new message stored in legacy root")
	}
	got, e := client.Attachment(ctx, id)
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("attachment integrity", e)
	}
	entries, _ = os.ReadDir(cache.dir)
	if len(entries) != 4 {
		t.Fatalf("lazy cache count %d", len(entries))
	}
	if _, e = admin.Sync(ctx, 0); e != nil {
		t.Fatal(e)
	}
	if e = admin.Delete(ctx, id); e != nil {
		t.Fatal("peer delete", e)
	}
	snap, e = client.Sync(ctx, 0)
	if e != nil || len(snap.Messages) != 1 {
		t.Fatal("expunged message still present", snap, e)
	}
	entries, _ = os.ReadDir(cache.dir)
	if len(entries) != 1 {
		t.Fatalf("deleted attachment cache retained %d", len(entries))
	}
	for i := 0; i < 2; i++ {
		_, ids, e := client.c.ConversationIndex(ctx, shard, chunkSubject(client.recordKey(shard), id, i))
		if e != nil || len(ids) != 0 {
			t.Fatal("chunk not expunged", ids, e)
		}
	}
	if e = client.Delete(ctx, snap.Messages[0].ID); e != nil {
		t.Fatal(e)
	}
	if ss, e := admin.Sync(ctx, 0); e != nil || len(ss.Messages) != 0 {
		t.Fatal("remote deletion not synchronized", ss, e)
	}
	r := Roster{Admin: "12345678", Peers: []Peer{{ID: "12345679", Name: "Client", Key: other}}}
	if e = admin.publishRoster(ctx, r); e != nil {
		t.Fatal(e)
	}
	peers, e := client.LoadRoster(ctx, "12345678")
	if e != nil || len(peers) != 1 || peers[0].Key != other {
		t.Fatal("roster failed", e)
	}
	if peers, e = stranger.LoadRoster(ctx, "12345679"); e != nil || peers != nil {
		t.Fatal("roster leaked", e)
	}
	r.Peers = []Peer{}
	if e = admin.publishRoster(ctx, r); e != nil {
		t.Fatal(e)
	}
	if peers, e = client.LoadRoster(ctx, "12345678"); e != nil || peers == nil || len(peers) != 0 {
		t.Fatal("roster removal not visible", e)
	}
	t.Log("independent TLS chat, Unicode, two chunks, lazy cache, peer EXPUNGE, encrypted roster")
}
