package relay

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"itom.local/core/exitpolicy"
)

// Routes loads the manager's atomic replacements at the next stream open.
// Existing streams own their connections and finish on their original route.
type Routes struct {
	policy                       *exitpolicy.Live
	selectedDirect, selectedExit atomic.Uint64
	path                         string
	mu                           sync.Mutex
	info                         os.FileInfo
	active                       *Dialer
	log                          func(string)
}

func OpenRoutes(path string) (*Routes, error) {
	return OpenRoutesWithLog(path, nil)
}

func OpenRoutesWithLog(path string, log func(string)) (*Routes, error) {
	r := &Routes{path: path, log: log}
	_, err := r.current()
	return r, err
}

// RequireConfiguredRoute persists the intent to use a configured egress before
// installing its config. A failed install may block new streams, never silently
// downgrade them. Removing the JSON is not an explicit policy change.
func RequireConfiguredRoute(path string) error {
	marker := path + ".required"
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	syncErr := f.Sync()
	if err := errors.Join(syncErr, f.Close()); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(marker))
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func (r *Routes) current() (*Dialer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := os.Stat(r.path)
	if errors.Is(err, os.ErrNotExist) && r.active == nil {
		if _, markerErr := os.Lstat(r.path + ".required"); errors.Is(markerErr, os.ErrNotExist) {
			return nil, nil
		} else if markerErr != nil {
			return nil, markerErr
		}
		return nil, errors.New("required egress configuration missing")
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
	// The live manager must never route around a failed encrypted exit.
	if c.DirectFallback != nil && *c.DirectFallback {
		return nil, errors.New("direct fallback is disabled for managed exits")
	}
	d, err := New(c)
	if err != nil {
		return nil, err
	}
	if err := RequireConfiguredRoute(r.path); err != nil {
		return nil, err
	}
	d.Log = r.log
	r.active, r.info = d, info
	return d, nil
}
func (r *Routes) Dial(ctx context.Context, target string, direct func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
	return r.DialNamed(ctx, target, "", direct)
}
func (r *Routes) NegotiationCounts() map[string]uint64 {
	d, err := r.current()
	if err != nil || d == nil {
		return nil
	}
	counts := d.NegotiationCounts()
	counts["policy_direct"] = r.selectedDirect.Load()
	counts["policy_exit"] = r.selectedExit.Load()
	return counts
}

// RouteMode reports configuration, not successful delivery. Missing or invalid
// replacements of an already configured route must remain blocked.
func (r *Routes) RouteMode() string {
	d, err := r.current()
	if err != nil {
		return "blocked"
	}
	if d == nil {
		return "direct"
	}
	if r.policy != nil {
		switch r.policy.Current().Mode {
		case exitpolicy.Direct:
			return "direct"
		case exitpolicy.Selective:
			return "selective"
		}
	}
	return d.RouteMode()
}
