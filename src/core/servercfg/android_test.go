package servercfg

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"itom.local/core/mailbox"
	"itom.local/core/wire"
	"itom.local/mailstream"
)

func testRC17Config() Config {
	c := Config{Schema: 1, Provider: "test", Server: wire.ID{1, 2, 3, 4, 5, 6}, Users: []User{{ID: "12345678", Name: "Test server / Тест", Key: strings.Repeat("ab", 32), Up: "itom-fixture-up", Down: "itom-fixture-down", Enabled: true}}}
	for i := 1; i <= 15; i++ {
		suffix := fmt.Sprint(i)
		if i == 1 {
			suffix = ""
		}
		if i == 4 {
			suffix = "004"
		}
		if i == 9 {
			suffix = "19"
		}
		pass := "TEST_ONLY_SHARED_PASSWORD"
		if i == 6 {
			pass = "TEST_ONLY_DIFFERENT_PASSWORD"
		}
		c.Accounts = append(c.Accounts, Account{ID: fmt.Sprintf("a%02d", i), Mail: mailbox.Config{Host: "imap.example.invalid", Port: 993, TLS: "tls", Username: "testmail" + suffix + "@example.invalid", Password: pass}})
	}
	return c
}

func testRC17Inflate(t *testing.T, data []byte) []byte {
	t.Helper()
	r, e := zlib.NewReader(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	result, e := io.ReadAll(io.LimitReader(r, androidInvitationLimit+1))
	if e != nil || len(result) > androidInvitationLimit {
		t.Fatal("invalid compressed invitation")
	}
	return result
}
func testRC17Same(t *testing.T, a, b []byte) {
	t.Helper()
	var x, y map[string]any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		t.Fatal("invalid fixture JSON")
	}
	// Exports made at different instants may differ by one second.
	delete(x, "expires_unix_seconds")
	delete(y, "expires_unix_seconds")
	if !reflect.DeepEqual(x, y) {
		t.Fatal("invitation fields changed")
	}
}
func TestRC17CompactAndEncryptedInvitations(t *testing.T) {
	c := testRC17Config()
	old, e := c.androidInvitation(c.Users[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	legacy := androidLinkPrefix + base64.RawURLEncoding.EncodeToString(old)
	compact, e := c.legacyLink(c.Users[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	data, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(compact, androidLinkPrefix+"z1."))
	if e != nil {
		t.Fatal(e)
	}
	expected := testRC17Inflate(t, data)
	testRC17Same(t, old, expected)
	locked, key, e := c.AndroidEncryptedLink(c.Users[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	sealed, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(locked, androidLinkPrefix+"e2."))
	if e != nil {
		t.Fatal(e)
	}
	k, e := base64.RawURLEncoding.DecodeString(key)
	if e != nil {
		t.Fatal(e)
	}
	block, e := aes.NewCipher(k)
	if e != nil {
		t.Fatal(e)
	}
	gcm, e := cipher.NewGCM(block)
	if e != nil {
		t.Fatal(e)
	}
	decrypted, e := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], []byte(androidEncryptedAAD))
	if e != nil {
		t.Fatal(e)
	}
	var fields []json.RawMessage
	if json.Unmarshal(testRC17Inflate(t, decrypted), &fields) != nil || len(fields) != 10 || string(fields[9]) != `["",""]` || len(locked) >= len(compact) {
		t.Fatal("invalid or oversized e2 invitation")
	}
	var rows [][]any
	if json.Unmarshal(fields[7], &rows) != nil || len(rows) != len(c.Accounts) {
		t.Fatal("account count")
	}
	for i, row := range rows {
		a := c.Accounts[i]
		if !reflect.DeepEqual(row, []any{a.ID, a.Mail.Username, a.Mail.Password, a.Mail.Host, float64(a.Mail.Port), a.Mail.TLS, a.Mail.DialIP}) {
			t.Fatal("account data loss")
		}
	}
	corrupt := append([]byte(nil), sealed...)
	corrupt[len(corrupt)-1] ^= 1
	if _, e := gcm.Open(nil, corrupt[:gcm.NonceSize()], corrupt[gcm.NonceSize():], []byte(androidEncryptedAAD)); e == nil {
		t.Fatal("tampering accepted")
	}
	if strings.Contains(locked, key) {
		t.Fatal("embedded key")
	}
	t.Logf("15-account mixed credential fixture: legacy %d characters, compact %d, encrypted %d (+%d separate key)", len(legacy), len(compact), len(locked), len(key))
	if len(compact)*5 > len(legacy) {
		t.Fatal("less than 80 percent reduction")
	}
	if path := os.Getenv("ITOM_RC17_TEST_VECTOR_PATH"); path != "" {
		// Test-only deterministic fake account configuration; do not generate from live state.
		fixture, _ := json.MarshalIndent(map[string]string{"legacy": legacy, "compact": compact, "encrypted": locked, "key": key}, "", "  ")
		if e := os.WriteFile(path, fixture, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestServerOwnedDNSInvitation(t *testing.T) {
	c := testRC17Config()
	c.DNS = &DNSTransport{DNSConfig: mailstream.DNSConfig{Domain: "t.example.invalid", Resolvers: []string{"192.0.2.10", "192.0.2.11"}}, Listen: "192.0.2.20:53"}
	for _, accounts := range [][]Account{c.Accounts, c.Accounts[:2]} {
		c.Accounts = accounts
		body, e := c.androidInvitation(c.Users[0].ID)
		if e != nil {
			t.Fatal(e)
		}
		var inv struct {
			Profile struct {
				DNS *mailstream.DNSConfig `json:"dns_transport"`
			} `json:"profile"`
		}
		if e = json.Unmarshal(body, &inv); e != nil || !reflect.DeepEqual(inv.Profile.DNS, c.DNSProfile()) {
			t.Fatal("missing DNS settings", e)
		}
		if bytes.Contains(body, []byte(c.DNS.Listen)) {
			t.Fatal("private bind leaked into profile")
		}
	}
	c.Accounts = testRC17Config().Accounts
	c.DNS = nil
	body, e := c.androidInvitation(c.Users[0].ID)
	if e != nil || bytes.Contains(body, []byte("dns_transport")) {
		t.Fatal("optional DNS", e)
	}
}

func (c Config) androidCompact(uid string) ([]byte, error) {
	body, err := c.androidInvitation(uid)
	if err != nil {
		return nil, err
	}
	defer clear(body)
	var compact bytes.Buffer
	if err := json.Compact(&compact, body); err != nil {
		return nil, err
	}
	defer clear(compact.Bytes())
	if compact.Len() > androidInvitationLimit {
		return nil, ErrConfigSize
	}
	return deflate(compact.Bytes())
}

func (c Config) legacyLink(uid string) (string, error) {
	body, err := c.androidCompact(uid)
	if err != nil {
		return "", err
	}
	defer clear(body)
	return androidLinkPrefix + "z1." + base64.RawURLEncoding.EncodeToString(body), nil
}

func TestProfileFloorAndResolverSlots(t *testing.T) {
	c := testRC17Config()
	c.Accounts = c.Accounts[:2]
	if c.RemoveAccount(c.Accounts[1].ID) == nil || len(c.Accounts) != 2 {
		t.Fatal("removed second mailbox")
	}
	for _, bad := range []FutureResolvers{{Backup: "192.0.2.1"}, {Primary: "invalid"}, {Primary: "::"}, {Primary: "192.0.2.1", Backup: "::ffff:192.0.2.1"}} {
		c.FutureResolvers = bad
		if c.Validate() == nil {
			t.Fatal("accepted unusable resolver pair")
		}
	}
	c.FutureResolvers = FutureResolvers{Primary: "192.0.2.1", Backup: "2001:db8::1"}
	if _, _, err := c.AndroidEncryptedLink(c.Users[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 0} {
		c.Accounts = c.Accounts[:n]
		if _, _, err := c.AndroidEncryptedLink(c.Users[0].ID); err == nil {
			t.Fatal("profile accepted with too few accounts")
		}
	}
}

func TestQuickInvitationVersionAndFreshNonce(t *testing.T) {
	c := testRC17Config()
	uid := c.Users[0].ID
	l1, err := c.AndroidQuickLink(uid)
	if err != nil {
		t.Fatal(err)
	}
	l2, err := c.AndroidQuickLink(uid)
	if err != nil || l1 == l2 || !strings.HasPrefix(l1, androidLinkPrefix+"e3.") {
		t.Fatal("missing or repeated bearer invitation")
	}
	key, err := base64.RawURLEncoding.DecodeString(androidQuickFormatKey)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	value, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(l1, androidLinkPrefix+"e3."))
	if err != nil || len(value) <= 28 {
		t.Fatal("bad envelope")
	}
	nonce, body := value[:12], value[12:]
	if _, err = g.Open(nil, nonce, body, []byte(androidEncryptedAAD)); err == nil {
		t.Fatal("links must not cross versions")
	}
	plain, err := g.Open(nil, nonce, body, []byte(androidQuickAAD))
	if err != nil {
		t.Fatal(err)
	}
	var fields []any
	if json.Unmarshal(testRC17Inflate(t, plain), &fields) != nil || len(fields) != 10 || fields[1] != uid {
		t.Fatal("missing profile fields")
	}
	c.Users[0].Enabled = false
	if _, err = c.AndroidQuickLink(uid); err == nil {
		t.Fatal("disabled registration exported")
	}
}
