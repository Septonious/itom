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
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"itom.local/core/mailbox"
	"itom.local/core/wire"
)

const MaxAttachment = 16 << 20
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
	mu        sync.Mutex
	cfg       mailbox.Config
	folder    string
	network   mailbox.NetworkDialer
	c         *mailbox.Client
	key       Key
	sender    string
	cache     *Cache
	rows      map[uint32]record
	validity  uint32
	indexHash [32]byte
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
	return &Session{cfg: cfg, folder: Folder(server), network: network, key: key, sender: sender, cache: cache, rows: map[uint32]record{}}, nil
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
	if e = s.c.EnsureConversation(ctx, s.folder); e != nil {
		_ = s.c.Close()
		s.c = nil
	}
	return e
}
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		_ = s.c.Close()
		s.c = nil
	}
	clear(s.rows)
	s.indexHash = [32]byte{}
}
func (s *Session) scope() string {
	h := sha256.Sum256([]byte(s.folder + "\x00" + s.cfg.Host + "\x00" + s.cfg.Username + "\x00" + tag(s.key)))
	return hex.EncodeToString(h[:])
}
func (s *Session) fetch(ctx context.Context, part string, v, uid uint32) (mailbox.Message, error) {
	if s.cache != nil {
		if b := s.cache.Get(s.scope()+part, v, uid); b != nil {
			return mailbox.Message{Folder: s.folder, Validity: v, UID: uid, MIME: b}, nil
		}
	}
	r, e := s.c.FetchExact(ctx, s.folder, v, []uint32{uid})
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
func (s *Session) sync(ctx context.Context, before uint32) (Snapshot, error) {
	if e := s.connect(ctx); e != nil {
		return Snapshot{}, e
	}
	subject := tag(s.key) + "M"
	v, ids, e := s.c.ConversationIndex(ctx, s.folder, subject)
	if e != nil {
		return Snapshot{}, e
	}
	if v != s.validity {
		clear(s.rows)
		s.validity = v
	}
	live := map[uint32]bool{}
	for _, id := range ids {
		live[id] = true
	}
	for id := range s.rows {
		if !live[id] {
			delete(s.rows, id)
		}
	}
	h := sha256.New()
	var word [4]byte
	binary.BigEndian.PutUint32(word[:], v)
	h.Write(word[:])
	for _, id := range ids {
		binary.BigEndian.PutUint32(word[:], id)
		h.Write(word[:])
	}
	var currentHash [32]byte
	copy(currentHash[:], h.Sum(nil))
	if s.cache != nil && currentHash != s.indexHash {
		s.cache.Reconcile(s.scope(), v, live, func(raw []byte) string {
			p, e := decode(s.key, subject, raw)
			if e != nil {
				return ""
			}
			defer clear(p)
			var m Message
			if json.Unmarshal(p, &m) != nil || !validMessage(m) {
				return ""
			}
			return m.ID
		})
	}
	s.indexHash = currentHash
	if before != 0 {
		n := sort.Search(len(ids), func(i int) bool { return ids[i] >= before })
		ids = ids[:n]
	}
	more := len(ids) > PageSize
	if more {
		ids = ids[len(ids)-PageSize:]
	}
	out := Snapshot{Messages: []Message{}, More: more}
	if len(ids) > 0 {
		out.Next = ids[0]
	}
	// Batch only missing metadata UIDs, never attachment UIDs. Keep each
	// provider command bounded and authenticate every complete record.
	newRows := map[uint32]mailbox.Message{}
	missing := []uint32{}
	for _, id := range ids {
		if _, ok := s.rows[id]; ok {
			continue
		}
		if s.cache != nil {
			if b := s.cache.Get(s.scope()+"-m", v, id); b != nil {
				if p, e := decode(s.key, subject, b); e == nil {
					clear(p)
					newRows[id] = mailbox.Message{Folder: s.folder, Validity: v, UID: id, MIME: b}
					continue
				}
				s.cache.Remove(s.scope()+"-m", v, id)
			}
		}
		missing = append(missing, id)
	}
	for len(missing) > 0 {
		n := min(32, len(missing))
		batch, e := s.c.FetchExact(ctx, s.folder, v, missing[:n])
		if e != nil {
			return Snapshot{}, e
		}
		for _, p := range batch {
			newRows[p.UID] = p
		}
		missing = missing[n:]
	}
	dedup := map[string]bool{}
	for _, id := range ids {
		r, ok := s.rows[id]
		if !ok {
			p, found := newRows[id]
			if !found {
				continue
			}
			plain, e := decode(s.key, subject, p.MIME)
			if e != nil {
				continue
			}
			var m Message
			e = json.Unmarshal(plain, &m)
			clear(plain)
			if e != nil || !validMessage(m) {
				continue
			}
			if s.cache != nil {
				s.cache.Put(s.scope()+"-m", v, id, p.MIME)
			}
			r = record{m, p}
			s.rows[id] = r
		}
		if !dedup[r.message.ID] {
			out.Messages = append(out.Messages, r.message)
			dedup[r.message.ID] = true
		}
	}
	// Bound resident plaintext even when browsing history. The disk cache contains ciphertext only.
	keep := map[uint32]bool{}
	for _, id := range ids {
		keep[id] = true
	}
	for id := range s.rows {
		if !keep[id] {
			delete(s.rows, id)
		}
	}
	return out, nil
}
func (s *Session) Send(ctx context.Context, text, name, mime string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	for i := 0; i < m.Chunks; i++ {
		subject := chunkSubject(s.key, m.ID, i)
		raw, e := encode(s.key, subject, data[i*chunkSize:min(len(data), (i+1)*chunkSize)])
		if e != nil {
			return e
		}
		if e = s.c.Append(ctx, s.folder, raw); e != nil {
			return e
		}
	}
	p, e := json.Marshal(m)
	if e != nil {
		return e
	}
	raw, e := encode(s.key, tag(s.key)+"M", p)
	clear(p)
	if e != nil {
		return e
	}
	return s.c.Append(ctx, s.folder, raw)
}
func chunkSubject(key Key, id string, i int) string {
	return fmt.Sprintf("%sA-%s-%04d", tag(key), id, i)
}
func (s *Session) find(id string) (record, error) {
	if !validID(id) {
		return record{}, ErrChat
	}
	for _, r := range s.rows {
		if r.message.ID == id {
			return r, nil
		}
	}
	return record{}, ErrUnavailable
}
func (s *Session) chunks(ctx context.Context, m Message) ([]byte, []mailbox.Message, error) {
	data := make([]byte, 0, m.Size)
	var records []mailbox.Message
	for i := 0; i < m.Chunks; i++ {
		subject := chunkSubject(s.key, m.ID, i)
		v, ids, e := s.c.ConversationIndex(ctx, s.folder, subject)
		if e != nil {
			return nil, nil, e
		}
		if v != s.validity || len(ids) != 1 {
			return nil, nil, ErrUnavailable
		}
		r, e := s.fetch(ctx, "-a-"+m.ID, v, ids[0])
		if e != nil {
			return nil, nil, e
		}
		p, e := decode(s.key, subject, r.MIME)
		if e != nil || len(p) != min(chunkSize, m.Size-i*chunkSize) {
			return nil, nil, ErrChat
		}
		if s.cache != nil {
			s.cache.Put(s.scope()+"-a-"+m.ID, v, r.UID, r.MIME)
		}
		data = append(data, p...)
		clear(p)
		records = append(records, r)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != m.Digest {
		return nil, nil, ErrChat
	}
	return data, records, nil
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
	b, _, e := s.chunks(ctx, r.message)
	return b, e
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
	// The manifest remains until all authenticated chunks are gone. A retry
	// after a partially successful EXPUNGE accepts already absent chunk UIDs.
	for i := 0; i < r.message.Chunks; i++ {
		subject := chunkSubject(s.key, r.message.ID, i)
		v, ids, e := s.c.ConversationIndex(ctx, s.folder, subject)
		if e != nil {
			return e
		}
		if v != r.physical.Validity || len(ids) > 4 {
			return ErrChat
		}
		for _, uid := range ids {
			p, e := s.fetch(ctx, "-a-"+r.message.ID, v, uid)
			if e != nil {
				return e
			}
			decoded, e := decode(s.key, subject, p.MIME)
			ok := e == nil && len(decoded) == min(chunkSize, r.message.Size-i*chunkSize)
			clear(decoded)
			if !ok {
				return ErrChat
			}
			if e = s.c.DeleteConversationMessage(ctx, p); e != nil {
				return e
			}
			if s.cache != nil {
				s.cache.Remove(s.scope()+"-a-"+r.message.ID, v, uid)
			}
		}
	}

	if e = s.c.DeleteConversationMessage(ctx, r.physical); e != nil {
		return e
	}
	delete(s.rows, r.physical.UID)
	if s.cache != nil {
		s.cache.Remove(s.scope()+"-m", r.physical.Validity, r.physical.UID)
		s.cache.RemoveAttachment(s.scope(), r.message.ID)
	}
	return nil
}
