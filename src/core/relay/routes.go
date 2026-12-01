package relay

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
)

// Routes loads the manager's atomic replacements at the next stream open.
// Existing streams own their connections and finish on their original route.
type Routes struct {
	path   string
	mu     sync.Mutex
	info   os.FileInfo
	active *Dialer
}

func OpenRoutes(path string) (*Routes, error) {
	r := &Routes{path: path}
	_, err := r.current()
	return r, err
}
func (r *Routes) current() (*Dialer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := os.Stat(r.path)
	if errors.Is(err, os.ErrNotExist) && r.active == nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.info != nil && os.SameFile(info, r.info) && info.ModTime() == r.info.ModTime() && info.Size() == r.info.Size() {
		return r.active, nil
	}
	c, err := Load(r.path)
	if err != nil {
		return nil, err
	}
	d, err := New(c)
	if err != nil {
		return nil, err
	}
	r.active, r.info = d, info
	return d, nil
}
func (r *Routes) Dial(ctx context.Context, target string, direct func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
	d, err := r.current()
	if err != nil {
		return nil, err
	}
	if d == nil {
		return direct(ctx, target)
	}
	return d.Dial(ctx, target, direct)
}
func (r *Routes) NegotiationCounts() map[string]uint64 {
	d, err := r.current()
	if err != nil || d == nil {
		return nil
	}
	return d.NegotiationCounts()
}
