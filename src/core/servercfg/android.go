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
	if len(c.Accounts) == 0 && c.DNS == nil {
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

// The compact link carries the exact invitation, without whitespace, in a
// versioned zlib stream. Dictionary backreferences preserve repeated usernames,
// password strings and other account fields losslessly (including numbering gaps).
// A bearer link is not confidential: recipients have all the profile secrets.
const androidInvitationLimit = 128 << 10
const androidLinkPrefix = "itom://import#"
const androidEncryptedAAD = "itom-invitation-e1"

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
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(compact.Bytes()); err != nil {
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

func (c Config) AndroidLink(uid string) (string, error) {
	body, err := c.androidCompact(uid)
	if err != nil {
		return "", err
	}
	defer clear(body)
	return androidLinkPrefix + "z1." + base64.RawURLEncoding.EncodeToString(body), nil
}

// AndroidEncryptedLink compresses before encryption and returns a random key
// separately. Sharing the key together with the link defeats confidentiality.
// This is an optional export mode; no password guessing or embedded key.
func (c Config) AndroidEncryptedLink(uid string) (link, unlockKey string, err error) {
	body, err := c.androidCompact(uid)
	if err != nil {
		return "", "", err
	}
	defer clear(body)
	key := make([]byte, 32)
	defer clear(key)
	if _, err = rand.Read(key); err != nil {
		return "", "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", "", err
	}
	sealed := gcm.Seal(nonce, nonce, body, []byte(androidEncryptedAAD))
	return androidLinkPrefix + "e1." + base64.RawURLEncoding.EncodeToString(sealed), base64.RawURLEncoding.EncodeToString(key), nil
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
