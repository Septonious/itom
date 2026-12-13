package servercfg

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"time"
)

// ExportAndroid writes the exact invitation consumed by the native app. The
// existing qualification profile remains available to probe tooling only.
func (c Config) androidInvitation(uid string) ([]byte, error) {
	if e := c.Validate(); e != nil {
		return nil, e
	}
	if !ValidProfileSize(len(c.Accounts)) {
		return nil, ErrConfig
	}
	var u User
	for _, x := range c.Users {
		if x.ID == uid && x.Enabled {
			u = x
		}
	}
	if u.ID == "" {
		return nil, ErrConfig
	}
	namespace := strings.TrimSuffix(u.Up, "-up")
	if namespace == u.Up || u.Down != namespace+"-down" {
		return nil, ErrConfig
	}
	id := hex.EncodeToString(c.Server[:])
	provider := "imap-" + id[:8]
	profileID := "itom-" + id[:16]
	keyref := "keystore:" + profileID + "-key"
	credentials := map[string]any{}
	accounts := []any{}
	for _, a := range c.Accounts {
		ref := "keystore:" + profileID + "-" + a.ID
		mode := "imaps"
		if a.Mail.TLS == "starttls" {
			mode = "starttls"
		}
		account := map[string]any{"id": a.ID, "name": a.Mail.Username, "host": a.Mail.Host, "port": a.Mail.Port, "tls": mode, "verify_certificate": true, "credential_ref": ref, "enabled": true, "provider_id": provider}
		if a.Mail.DialIP != "" {
			account["dial_ip"] = a.Mail.DialIP
		}
		accounts = append(accounts, account)
		credentials[ref] = map[string]string{"username": a.Mail.Username, "password": a.Mail.Password}
	}
	key, e := hex.DecodeString(u.Key)
	if e != nil {
		return nil, e
	}
	defer clear(key)
	pair := sha256.Sum256([]byte(id + "/" + u.ID))
	profile := map[string]any{"schema_version": 2, "profile_id": profileID, "name": u.Name, "server_id": id, "user_id": u.ID, "provider_id": provider, "encryption_key_ref": keyref, "mailbox_namespace": namespace, "accounts": accounts, "transport_profile": "imap-tcp-v1"}
	profile["transport_resources"] = c.TransportForUsers()
	profile["future_resolvers"] = c.FutureResolvers
	if c.DNS != nil {
		profile["dns_transport"] = c.DNSProfile()
	}
	invitation := map[string]any{"schema_version": 2, "wire_version": 2, "profile": profile, "pair_id": hex.EncodeToString(pair[:16]), "psk_base64": base64.StdEncoding.EncodeToString(key), "credentials": credentials, "expires_unix_seconds": time.Now().Add(30 * 24 * time.Hour).Unix()}
	body, e := json.MarshalIndent(invitation, "", "  ")
	if e != nil {
		return nil, e
	}
	if len(body) > MaxConfigBytes {
		return nil, ErrConfigSize
	}
	return body, nil
}

const androidInvitationLimit = 128 << 10
const androidLinkPrefix = "itom://import#"
const androidEncryptedAAD = "itom-invitation-e2"

// E2 stores variable fields once. Profile, provider, pair and credential IDs
// are derived by Android with the same rules as the full JSON invitation.
func (c Config) compactFields(uid string) ([]byte, error) {
	if err := c.Validate(); err != nil || !ValidProfileSize(len(c.Accounts)) {
		return nil, ErrConfig
	}
	var u User
	for _, x := range c.Users {
		if x.ID == uid && x.Enabled {
			u = x
			break
		}
	}
	ns := strings.TrimSuffix(u.Up, "-up")
	if u.ID == "" || ns == u.Up || u.Down != ns+"-down" {
		return nil, ErrConfig
	}
	key, err := hex.DecodeString(u.Key)
	if err != nil {
		return nil, ErrConfig
	}
	defer clear(key)
	t := c.TransportForUsers()
	rows := make([]any, 0, len(c.Accounts))
	for _, a := range c.Accounts {
		v := a.Mail
		rows = append(rows, []any{a.ID, v.Username, v.Password, v.Host, v.Port, v.TLS, v.DialIP})
	}
	var dns any
	if d := c.DNSProfile(); d != nil {
		dns = []any{d.Domain, d.Resolvers, d.ParallelFeedback, d.HybridData}
	}
	return json.Marshal([]any{hex.EncodeToString(c.Server[:]), u.ID, u.Name, ns, key, time.Now().Add(30 * 24 * time.Hour).Unix(),
		[]any{t.Layout, t.DataShards, t.AccountSessions, t.EndpointConnections, t.LoginParallelism, t.Participants},
		rows, dns, []string{c.FutureResolvers.Primary, c.FutureResolvers.Backup}})
}

func deflate(raw []byte) ([]byte, error) {
	if len(raw) > androidInvitationLimit {
		return nil, ErrConfigSize
	}
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(raw); err != nil {
		_ = writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if compressed.Len() > androidInvitationLimit {
		return nil, ErrConfigSize
	}
	return compressed.Bytes(), nil
}

// AndroidEncryptedLink compresses before encryption and returns a random key
// separately. Sharing the key together with the link defeats confidentiality.
func (c Config) AndroidEncryptedLink(uid string) (link, unlockKey string, err error) {
	key := make([]byte, 32)
	defer clear(key)
	if _, err = rand.Read(key); err != nil {
		return "", "", err
	}
	link, err = c.androidSealedLink(uid, key, "e2.", androidEncryptedAAD)
	if err != nil {
		return "", "", err
	}
	return link, base64.RawURLEncoding.EncodeToString(key), nil
}

// E3 is a bearer invitation. This public format constant is shared with the
// Android decoder across releases. It must never protect E2 or server state.
// Anyone with an E3 link can recover all credentials inside it.
const androidQuickFormatKey = "Aopn9brc2H2xJwH6N0QYL7AfoYu-c5M7HLKdBY4SMXU"
const androidQuickAAD = "itom-invitation-e3"

func (c Config) AndroidQuickLink(uid string) (string, error) {
	key, err := base64.RawURLEncoding.DecodeString(androidQuickFormatKey)
	if err != nil || len(key) != 32 {
		return "", ErrConfig
	}
	defer clear(key)
	return c.androidSealedLink(uid, key, "e3.", androidQuickAAD)
}

func (c Config) androidSealedLink(uid string, key []byte, version, aad string) (string, error) {
	raw, err := c.compactFields(uid)
	if err != nil {
		return "", err
	}
	defer clear(raw)
	body, err := deflate(raw)
	if err != nil {
		return "", err
	}
	defer clear(body)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, body, []byte(aad))
	return androidLinkPrefix + version + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// ExportAndroid remains available for tools; the interactive manager uses a link.
func (c Config) ExportAndroid(uid, path string) error {
	body, e := c.androidInvitation(uid)
	if e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(body)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		os.Remove(path)
		return e
	}
	return closeErr
}
