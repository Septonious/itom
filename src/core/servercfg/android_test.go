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
	compact, e := c.AndroidLink(c.Users[0].ID)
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
	sealed, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(locked, androidLinkPrefix+"e1."))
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
	testRC17Same(t, old, testRC17Inflate(t, decrypted))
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
	for _, accounts := range [][]Account{c.Accounts, nil} {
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
