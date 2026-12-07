// Package chat stores authenticated encrypted conversations on the first mail
// account, independently of VPN sessions. Subjects are opaque routing labels;
// the provider still observes ciphertext sizes, timing and mailbox access.
package chat

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"itom.local/core/mailbox"
	"itom.local/core/wire"
)

const MaxAttachment = 32 << 20
const chunkSize = 512 << 10
const MaxText = 16 << 10
const PageSize = 100

var ErrChat = errors.New("CHAT_INVALID_RECORD")
var ErrUnavailable = errors.New("CHAT_UNAVAILABLE")

type Key [32]byte
type Peer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Key  Key    `json:"key"`
}
type Message struct {
	ID     string `json:"id"`
	Sender string `json:"sender"`
	Text   string `json:"text"`
	Time   int64  `json:"time"`
	Name   string `json:"name,omitempty"`
	MIME   string `json:"mime,omitempty"`
	Size   int    `json:"size,omitempty"`
	Chunks int    `json:"chunks,omitempty"`
	Digest string `json:"digest,omitempty"`
}
type Snapshot struct {
	Messages []Message `json:"messages"`
	More     bool      `json:"more"`
	Next     uint32    `json:"next"`
}
type record struct {
	message  Message
	physical mailbox.Message
}
type Session struct {
	mu          sync.Mutex
	cfg         mailbox.Config
	folder      string
	network     mailbox.NetworkDialer
	c           *mailbox.Client
	key         Key
	sender      string
	cache       *Cache
	rows        map[string]record
	indexHashes map[string][32]byte
	indices     map[string]cachedIndex
	cursors     map[uint32]map[string]pageBoundary
	nextCursor  map[uint32]uint32
	cursorSeq   uint32
	limits      folderLimits
}

func derive(key []byte, label string) Key {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(label))
	var out Key
	copy(out[:], h.Sum(nil))
	return out
}
func ConversationKey(server wire.ID, uid, psk string) (Key, error) {
	raw, e := hex.DecodeString(psk)
	if e != nil || len(raw) != 32 || len(uid) != 8 || server == (wire.ID{}) {
		return Key{}, ErrChat
	}
	defer clear(raw)
	return derive(raw, "ITOM/chat/v1/"+hex.EncodeToString(server[:])+"/"+uid), nil
}
func Folder(server wire.ID) string { return "ITOM-CHAT-PROTECTED-" + hex.EncodeToString(server[:]) }
func tag(key Key) string {
	k := derive(key[:], "ITOM/chat/v1/subject")
	return "ITOMCHAT1-" + hex.EncodeToString(k[:16]) + "-"
}
func box(key Key) (cipher.AEAD, error) {
	k := derive(key[:], "ITOM/chat/v1/body")
	a, e := aes.NewCipher(k[:])
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(a)
}
func seal(key Key, subject string, plain []byte) ([]byte, error) {
	a, e := box(key)
	if e != nil {
		return nil, e
	}
	n := make([]byte, a.NonceSize())
	if _, e = rand.Read(n); e != nil {
		return nil, e
	}
	return a.Seal(n, n, plain, []byte(subject)), nil
}
func unseal(key Key, subject string, raw []byte) ([]byte, error) {
	a, e := box(key)
	if e != nil {
		return nil, e
	}
	if len(raw) < a.NonceSize()+a.Overhead() {
		return nil, ErrChat
	}
	return a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(subject))
}
func encode(key Key, subject string, plain []byte) ([]byte, error) {
	b, e := seal(key, subject, plain)
	if e != nil {
		return nil, e
	}
	r, e := mailbox.Encode(b)
	if e != nil {
		return nil, e
	}
	return bytes.Replace(r, []byte("Subject: ITOM\r\n"), []byte("Subject: "+subject+"\r\n"), 1), nil
}
func decode(key Key, subject string, raw []byte) ([]byte, error) {
	m, e := mail.ReadMessage(bytes.NewReader(raw))
	if e != nil || m.Header.Get("Subject") != subject {
		return nil, ErrChat
	}
	b, e := mailbox.Decode(raw)
	if e != nil {
		return nil, e
	}
	return unseal(key, subject, b)
}
func validID(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 16 && s == strings.ToLower(s)
}
func validMessage(m Message) bool {
	if !validID(m.ID) || !utf8.ValidString(m.Text) || len(m.Text) > MaxText || (m.Sender != "admin" && m.Sender != "client") || m.Time <= 0 {
		return false
	}
	if m.Size == 0 {
		return m.Chunks == 0 && m.Name == "" && m.Digest == "" && m.Text != ""
	}
	d, e := hex.DecodeString(m.Digest)
	return m.Size > 0 && m.Size <= MaxAttachment && m.Chunks == (m.Size+chunkSize-1)/chunkSize && e == nil && len(d) == 32 && len(m.Name) > 0 && len(m.Name) <= 256 && !strings.ContainsAny(m.Name, "/\\\x00\r\n") && utf8.ValidString(m.Name) && len(m.MIME) <= 128 && !strings.ContainsAny(m.MIME, "\r\n\x00")
}
func New(cfg mailbox.Config, server wire.ID, key Key, sender string, network mailbox.NetworkDialer, cache *Cache) (*Session, error) {
	if cfg.Validate() != nil || server == (wire.ID{}) || key == (Key{}) || (sender != "admin" && sender != "client") {
		return nil, ErrChat
	}
	return &Session{cfg: cfg, folder: Folder(server), network: network, key: key, sender: sender, cache: cache, rows: map[string]record{}, indexHashes: map[string][32]byte{}, indices: map[string]cachedIndex{}, cursors: map[uint32]map[string]pageBoundary{}, nextCursor: map[uint32]uint32{}, limits: defaultFolderLimits()}, nil
}
func (s *Session) connect(ctx context.Context) error {
	if s.c != nil && s.c.Ready() {
		return nil
	}
	if s.c != nil {
		_ = s.c.Close()
	}
	var e error
	s.c, e = mailbox.DialWithNetwork(ctx, s.cfg, []string{s.folder}, s.network)
	if e != nil {
		return e
	}
	return nil
}
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		_ = s.c.Close()
		s.c = nil
	}
	clear(s.rows)
	clear(s.indexHashes)
	clear(s.indices)
	clear(s.cursors)
	clear(s.nextCursor)
}
func (s *Session) recordKey(folder string) Key {
	if folder == s.folder {
		return s.key
	}
	return derive(s.key[:], "ITOM/chat/v2/record/"+folder)
}
func (s *Session) scopeFor(folder string) string {
	h := sha256.Sum256([]byte(folder + "\x00" + s.cfg.Host + "\x00" + s.cfg.Username + "\x00" + tag(s.key)))
	return hex.EncodeToString(h[:])
}
func (s *Session) fetch(ctx context.Context, folder, part string, v, uid uint32) (mailbox.Message, error) {
	if s.cache != nil {
		if b := s.cache.Get(s.scopeFor(folder)+part, v, uid); b != nil {
			return mailbox.Message{Folder: folder, Validity: v, UID: uid, MIME: b}, nil
		}
	}
	r, e := s.c.FetchExact(ctx, folder, v, []uint32{uid})
	if e != nil {
		return mailbox.Message{}, e
	}
	if len(r) != 1 {
		return mailbox.Message{}, ErrUnavailable
	}
	return r[0], nil
}
func (s *Session) Sync(ctx context.Context, before uint32) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sync(ctx, before)
}

func (s *Session) Send(ctx context.Context, text, name, mime string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(data) > MaxAttachment {
		return ErrChat
	}
	id := make([]byte, 16)
	if _, e := rand.Read(id); e != nil {
		return e
	}
	m := Message{ID: hex.EncodeToString(id), Sender: s.sender, Text: text, Time: time.Now().UnixMilli()}
	if len(data) > 0 {
		m.Name, m.MIME, m.Size, m.Chunks = name, mime, len(data), (len(data)+chunkSize-1)/chunkSize
		d := sha256.Sum256(data)
		m.Digest = hex.EncodeToString(d[:])
	}
	if !validMessage(m) {
		return ErrChat
	}
	if e := s.connect(ctx); e != nil {
		return e
	}
	p, e := json.Marshal(m)
	if e != nil {
		return e
	}
	defer clear(p)
	raw, e := encode(s.key, tag(s.key)+"M", p)
	if e != nil {
		return e
	}
	// Reserve the entire encoded batch, including manifest and every chunk,
	// before sending a single APPEND. Encoding is deterministic in length.
	count := m.Chunks + 1
	size := int64(len(raw)) + recordOverhead
	for i := 0; i < m.Chunks; i++ {
		n := min(chunkSize, m.Size-i*chunkSize)
		encoded, e := mailbox.EncodedSize(n + 28)
		if e != nil {
			return e
		}
		size += int64(encoded) + int64(len(chunkSubject(s.key, m.ID, i))-len("ITOM")) + recordOverhead
	}
	lease := s.writer()
	lease.mu.Lock()
	defer lease.mu.Unlock()
	folder, e := s.reserveFolder(ctx, lease, count, size)
	if e != nil {
		return e
	}
	// Once reserved, unknown outcomes never refund a folder's budget. A failed
	// batch seals this writer's shard; the manifest is always published last.
	key := s.recordKey(folder)
	raw, e = encode(key, tag(key)+"M", p)
	if e != nil {
		return e
	}
	committed := false
	defer func() {
		if !committed {
			lease.folder = ""
		}
	}()
	for i := 0; i < m.Chunks; i++ {
		subject := chunkSubject(key, m.ID, i)
		chunk, e := encode(key, subject, data[i*chunkSize:min(len(data), (i+1)*chunkSize)])
		if e != nil {
			return e
		}
		if e = s.c.Append(ctx, folder, chunk); e != nil {
			return e
		}
	}
	if e = s.c.Append(ctx, folder, raw); e != nil {
		return e
	}
	committed = true
	return nil
}
func chunkSubject(key Key, id string, i int) string {
	return fmt.Sprintf("%sA-%s-%04d", tag(key), id, i)
}
func (s *Session) find(id string) (record, error) {
	if !validID(id) {
		return record{}, ErrChat
	}
	r, ok := s.rows[id]
	if !ok {
		return record{}, ErrUnavailable
	}
	return r, nil
}
func (s *Session) chunks(ctx context.Context, r record) ([]byte, error) {
	m := r.message
	folder, validity := r.physical.Folder, r.physical.Validity
	key := s.recordKey(folder)
	data := make([]byte, 0, m.Size)
	for i := 0; i < m.Chunks; i++ {
		subject := chunkSubject(key, m.ID, i)
		v, ids, e := s.c.ConversationIndex(ctx, folder, subject)
		if e != nil {
			return nil, e
		}
		if v != validity || len(ids) != 1 {
			return nil, ErrUnavailable
		}
		r, e := s.fetch(ctx, folder, "-a-"+m.ID, v, ids[0])
		if e != nil {
			return nil, e
		}
		p, e := decode(key, subject, r.MIME)
		if e != nil || len(p) != min(chunkSize, m.Size-i*chunkSize) {
			return nil, ErrChat
		}
		if s.cache != nil {
			s.cache.Put(s.scopeFor(folder)+"-a-"+m.ID, v, r.UID, r.MIME)
		}
		data = append(data, p...)
		clear(p)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != m.Digest {
		return nil, ErrChat
	}
	return data, nil
}
func (s *Session) Attachment(ctx context.Context, id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.find(id)
	if e != nil || r.message.Size == 0 {
		return nil, ErrChat
	}
	if e = s.connect(ctx); e != nil {
		return nil, e
	}
	if e = s.authorizeRecord(ctx, r); e != nil {
		return nil, e
	}
	return s.chunks(ctx, r)
}
func (s *Session) Delete(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.find(id)
	if e != nil {
		return e
	}
	if e = s.connect(ctx); e != nil {
		return e
	}
	folder := r.physical.Folder
	if e = s.authorizeRecord(ctx, r); e != nil {
		return e
	}
	key := s.recordKey(folder)
	// The manifest remains until all authenticated chunks are gone. A retry
	// after a partially successful EXPUNGE accepts already absent chunk UIDs.
	for i := 0; i < r.message.Chunks; i++ {
		subject := chunkSubject(key, r.message.ID, i)
		v, ids, e := s.c.ConversationIndex(ctx, folder, subject)
		if e != nil {
			return e
		}
		if v != r.physical.Validity || len(ids) > 4 {
			return ErrChat
		}
		for _, uid := range ids {
			p, e := s.fetch(ctx, folder, "-a-"+r.message.ID, v, uid)
			if e != nil {
				return e
			}
			decoded, e := decode(key, subject, p.MIME)
			ok := e == nil && len(decoded) == min(chunkSize, r.message.Size-i*chunkSize)
			clear(decoded)
			if !ok {
				return ErrChat
			}
			if e = s.c.DeleteConversationMessage(ctx, p); e != nil {
				return e
			}
			if s.cache != nil {
				s.cache.Remove(s.scopeFor(folder)+"-a-"+r.message.ID, v, uid)
			}
		}
	}

	if e = s.c.DeleteConversationMessage(ctx, r.physical); e != nil {
		return e
	}
	delete(s.rows, r.message.ID)
	if s.cache != nil {
		s.cache.Remove(s.scopeFor(folder)+"-m", r.physical.Validity, r.physical.UID)
		s.cache.RemoveAttachment(s.scopeFor(folder), r.message.ID)
	}
	return nil
}

// Reconnect may have lost the connection-scoped folder allowlist.
func (s *Session) authorizeRecord(ctx context.Context, r record) error {
	legacy, folders, e := s.c.ConversationShards(ctx, s.folder, s.prefix())
	if e != nil {
		return e
	}
	if legacy && r.physical.Folder == s.folder {
		return nil
	}
	for _, f := range folders {
		if f == r.physical.Folder {
			return nil
		}
	}
	return ErrUnavailable
}
