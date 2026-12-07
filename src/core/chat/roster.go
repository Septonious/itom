package chat

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
	"itom.local/core/wire"
	"time"
)

type Roster struct {
	Admin string `json:"admin"`
	Peers []Peer `json:"peers"`
}

func rosterKey(key Key) Key { return derive(key[:], "ITOM/chat/v1/roster") }
func validRoster(r Roster) bool {
	if len(r.Admin) != 8 || len(r.Peers) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range r.Peers {
		if len(p.ID) != 8 || p.ID == r.Admin || seen[p.ID] || len(p.Name) == 0 || len(p.Name) > 256 || p.Key == (Key{}) {
			return false
		}
		seen[p.ID] = true
	}
	return true
}
func (s *Session) LoadRoster(ctx context.Context, uid string) ([]Peer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.connect(ctx); e != nil {
		return nil, e
	}
	k := rosterKey(s.key)
	subject := tag(k) + "R"
	folder, exists, e := s.c.ConversationRoster(ctx, s.folder, false)
	if e != nil {
		return nil, e
	}
	var v uint32
	var ids []uint32
	if exists {
		v, ids, e = s.c.ConversationIndex(ctx, folder, subject)
		if e != nil {
			return nil, e
		}
	}
	if len(ids) == 0 { // RC15 compatibility, read only; do not copy old records.
		legacy, e := s.c.LegacyConversationExists(ctx, s.folder)
		if e != nil {
			return nil, e
		}
		if !legacy {
			return nil, nil
		}
		folder = s.folder
		v, ids, e = s.c.ConversationIndex(ctx, folder, subject)
		if e != nil {
			return nil, e
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, e := s.c.FetchExact(ctx, folder, v, []uint32{ids[len(ids)-1]})
	if e != nil || len(rows) != 1 {
		return nil, ErrUnavailable
	}
	p, e := decode(k, subject, rows[0].MIME)
	if e != nil {
		return nil, e
	}
	defer clear(p)
	var r Roster
	if json.Unmarshal(p, &r) != nil || !validRoster(r) || r.Admin != uid {
		return nil, ErrChat
	}
	return r.Peers, nil
}
func (s *Session) publishRoster(ctx context.Context, r Roster) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validRoster(r) {
		return ErrChat
	}
	if e := s.connect(ctx); e != nil {
		return e
	}
	folder, _, e := s.c.ConversationRoster(ctx, s.folder, true)
	if e != nil {
		return e
	}
	k := rosterKey(s.key)
	subject := tag(k) + "R"
	v, ids, e := s.c.ConversationIndex(ctx, folder, subject)
	if e != nil {
		return e
	}
	plain, e := json.Marshal(r)
	if e != nil {
		return e
	}
	defer clear(plain)
	var old []mailbox.Message
	var current bool
	// Read the latest roster only, and clean bounded older authenticated revisions.
	if len(ids) > 32 {
		ids = ids[len(ids)-32:]
	}
	for _, id := range ids {
		rows, e := s.c.FetchExact(ctx, folder, v, []uint32{id})
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			continue
		}
		p, e := decode(k, subject, rows[0].MIME)
		if e != nil {
			continue
		}
		if id == ids[len(ids)-1] && sha256.Sum256(p) == sha256.Sum256(plain) {
			current = true
		} else {
			old = append(old, rows[0])
		}
		clear(p)
	}
	if !current {
		raw, e := encode(k, subject, plain)
		if e != nil {
			return e
		}
		if e = s.c.Append(ctx, folder, raw); e != nil {
			return e
		}
	}
	for _, m := range old {
		if e = s.c.DeleteConversationMessage(ctx, m); e != nil {
			return e
		}
	}
	return nil
}
func serverRoster(c servercfg.Config) (servercfg.User, Roster, error) {
	var admin servercfg.User
	r := Roster{Peers: []Peer{}}
	for _, u := range c.Users {
		if u.Enabled && u.Name == "admin" {
			if admin.ID != "" {
				return admin, r, ErrChat
			}
			admin = u
		}
	}
	if admin.ID == "" {
		return admin, r, nil
	}
	r.Admin = admin.ID
	for _, u := range c.Users {
		if !u.Enabled || u.ID == admin.ID {
			continue
		}
		k, e := ConversationKey(c.Server, u.ID, u.Key)
		if e != nil {
			return admin, r, e
		}
		r.Peers = append(r.Peers, Peer{ID: u.ID, Name: u.Name, Key: k})
	}
	return admin, r, nil
}

// PublishServerRoster uses the same configured admin identity as adminserver.
// Derived conversation keys only, never raw VPN keys, leave the server DB.
func PublishServerRoster(ctx context.Context, c servercfg.Config) error {
	admin, r, e := serverRoster(c)
	if e != nil || admin.ID == "" {
		return e
	}
	if len(c.Accounts) == 0 {
		return ErrUnavailable
	}
	k, e := ConversationKey(c.Server, admin.ID, admin.Key)
	if e != nil {
		return e
	}
	s, e := New(c.Accounts[0].Mail, c.Server, k, "admin", nil, nil)
	if e != nil {
		return e
	}
	defer s.Close()
	return s.publishRoster(ctx, r)
}

// RunRosterPublisher is a server-side metadata publisher, not a chat reader.
// It does not enter the startup critical path or add a permanent IMAP socket.
func RunRosterPublisher(ctx context.Context, load func() (servercfg.Config, error), report func(string)) {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	var last [32]byte
	var success time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		c, e := load()
		if e == nil {
			admin, r, er := serverRoster(c)
			if er == nil && admin.ID != "" && len(c.Accounts) > 0 {
				body, _ := json.Marshal(struct {
					Server  wire.ID
					Account string
					Admin   servercfg.User
					Roster  Roster
				}{c.Server, c.Accounts[0].Mail.Host + "/" + c.Accounts[0].Mail.Username, admin, r})
				sum := sha256.Sum256(body)
				clear(body)
				if sum != last || time.Since(success) > 10*time.Minute {
					call, cancel := context.WithTimeout(ctx, 25*time.Second)
					er = PublishServerRoster(call, c)
					cancel()
					if er == nil {
						last, success = sum, time.Now()
					} else if report != nil && !errors.Is(er, context.Canceled) {
						report("event=chat_roster_publish_failed")
					}
				}
			}
		}
		timer.Reset(30 * time.Second)
	}
}
