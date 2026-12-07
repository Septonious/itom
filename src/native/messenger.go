package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"itom.local/core/chat"
	"itom.local/core/mailbox"
	"itom.local/core/netroute"
	"itom.local/core/servercfg"
	"itom.local/core/wire"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"time"
)

// MessengerHost is independent of the TUN client lifecycle. Both callbacks
// must use the same underlying network, even when the VPN is disconnected.
type MessengerHost interface {
	Protect(fd int) bool
	Lookup(host string) string
}
type messengerConfig struct {
	Server  wire.ID        `json:"server"`
	User    servercfg.User `json:"user"`
	Account mailbox.Config `json:"account"`
}
type Messenger struct {
	mu             sync.Mutex
	ctx            context.Context
	cancel         context.CancelFunc
	cfg            messengerConfig
	own            chat.Key
	network        *netroute.Dialer
	cache          *chat.Cache
	root, selected *chat.Session
	peers          map[string]chat.Peer
	selectedID     string
	admin          bool
	closed         bool
}

// NewMessenger is lazy: no DNS, login, cache read or conversation preload.
func NewMessenger(raw, cacheDir string, host MessengerHost) (*Messenger, error) {
	if host == nil || len(raw) > 65536 || cacheDir == "" {
		return nil, chat.ErrChat
	}
	var cfg messengerConfig
	if json.Unmarshal([]byte(raw), &cfg) != nil || cfg.Account.Validate() != nil {
		return nil, chat.ErrChat
	}
	key, e := chat.ConversationKey(cfg.Server, cfg.User.ID, cfg.User.Key)
	if e != nil {
		return nil, e
	}
	cfg.User.Key = ""
	ctx, cancel := context.WithCancel(context.Background())
	m := &Messenger{ctx: ctx, cancel: cancel, cfg: cfg, own: key, cache: chat.NewCache(cacheDir), peers: map[string]chat.Peer{}}
	slots := make(chan struct{}, 2)
	m.network = &netroute.Dialer{Socket: net.Dialer{Timeout: 15 * time.Second, Control: func(_, _ string, r syscall.RawConn) error {
		ok := false
		e := r.Control(func(fd uintptr) { ok = host.Protect(int(fd)) })
		if e != nil {
			return e
		}
		if !ok {
			return netroute.ErrProtect
		}
		return nil
	}}, Lookup: func(call context.Context, name string) ([]netip.Addr, error) {
		select {
		case slots <- struct{}{}:
		case <-call.Done():
			return nil, call.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		result := make(chan string, 1)
		go func() { defer func() { <-slots }(); result <- host.Lookup(name) }()
		select {
		case raw := <-result:
			var list []string
			if json.Unmarshal([]byte(raw), &list) != nil || len(list) > 64 {
				return nil, errors.New("CHAT_DNS")
			}
			var ips []netip.Addr
			for _, s := range list {
				if ip, e := netip.ParseAddr(s); e == nil {
					ips = append(ips, ip)
				}
			}
			return ips, nil
		case <-call.Done():
			return nil, call.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	m.root, e = chat.New(cfg.Account, cfg.Server, key, "client", m.network, nil)
	if e != nil {
		cancel()
		return nil, e
	}
	return m, nil
}
func (m *Messenger) Cancel() { m.cancel() }
func (m *Messenger) Close() {
	m.cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	if m.selected != nil {
		m.selected.Close()
	}
	m.root.Close()
	clear(m.peers)
	m.own = chat.Key{}
	m.cfg.Account.Password = ""
}
func (m *Messenger) Chats() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "", chat.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	defer cancel()
	peers, e := m.root.LoadRoster(ctx, m.cfg.User.ID)
	if e != nil {
		return "", e
	}
	m.root.Close() // release the roster socket before selected-chat polling
	type entry struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	out := struct {
		Admin bool    `json:"admin"`
		Chats []entry `json:"chats"`
	}{Chats: []entry{}}
	m.admin = peers != nil
	out.Admin = m.admin
	next := map[string]chat.Peer{}
	if peers == nil {
		next["admin"] = chat.Peer{ID: "admin", Name: "Administrator", Key: m.own}
		out.Chats = append(out.Chats, entry{"admin", "Administrator"})
	} else {
		for _, p := range peers {
			next[p.ID] = p
			out.Chats = append(out.Chats, entry{p.ID, p.Name})
		}
	}
	if old, ok := m.peers[m.selectedID]; m.selected != nil && (!ok || next[m.selectedID].Key != old.Key) {
		m.selected.Close()
		m.selected = nil
		m.selectedID = ""
	}
	m.peers = next
	b, e := json.Marshal(out)
	return string(b), e
}
func (m *Messenger) Select(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return chat.ErrUnavailable
	}
	if id == m.selectedID && m.selected != nil {
		return nil
	}
	if m.selected != nil {
		m.selected.Close()
		m.selected = nil
		m.selectedID = ""
	}
	if id == "" {
		return nil
	}
	p, ok := m.peers[id]
	if !ok {
		return chat.ErrUnavailable
	}
	role := "client"
	if m.admin {
		role = "admin"
	}
	s, e := chat.New(m.cfg.Account, m.cfg.Server, p.Key, role, m.network, m.cache)
	if e != nil {
		return e
	}
	m.selected = s
	m.selectedID = id
	return nil
}
func (m *Messenger) Sync(before int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.selected == nil || before < 0 || before > 0xffffffff {
		return "", chat.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(m.ctx, 60*time.Second)
	defer cancel()
	snap, e := m.selected.Sync(ctx, uint32(before))
	if e != nil {
		return "", e
	}
	b, e := json.Marshal(snap)
	return string(b), e
}
func (m *Messenger) Send(text, name, mime string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.selected == nil {
		return chat.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(m.ctx, 10*time.Minute)
	defer cancel()
	return m.selected.Send(ctx, text, name, mime, data)
}
func (m *Messenger) Attachment(id string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.selected == nil {
		return nil, chat.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(m.ctx, 10*time.Minute)
	defer cancel()
	return m.selected.Attachment(ctx, id)
}
func (m *Messenger) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.selected == nil {
		return chat.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(m.ctx, 10*time.Minute)
	defer cancel()
	return m.selected.Delete(ctx, id)
}
