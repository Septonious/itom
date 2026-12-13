package exitpolicy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Cached never accesses the network. The CLI and live matcher use the
// identical validation path, including the checksum on restart.
func Cached(root string, c Config) (*Policy, error) {
	if c.Mode != Selective || len(c.Rulesets) == 0 {
		return c.compile("")
	}
	r, err := Status(root)
	if err != nil {
		return nil, err
	}
	return r.load(root, c)
}

func Update(ctx context.Context, root string, c Config) (*Policy, error) {
	if c.Mode != Selective || len(c.Rulesets) == 0 {
		return c.compile("")
	}
	return upstream.refresh(ctx, root, c)
}

type Live struct {
	current atomic.Pointer[Policy]
}

func (l *Live) Current() *Policy { return l.current.Load() }

// A cold cache keeps the previous all-exit behaviour until both databases
// pass validation. In particular it must never classify an unknown rule as
// direct. Cached policies remain usable during all background I/O.
func Watch(ctx context.Context, root string, log func(string)) *Live {
	l := &Live{}
	l.current.Store(&Policy{Mode: All})
	if log == nil {
		log = func(string) {}
	}
	var config, manifest os.FileInfo
	var active Config
	var paired, seen bool
	var next time.Time
	load := func() {
		info, confErr := os.Stat(filepath.Join(root, File))
		data, _ := os.Stat(filepath.Join(root, cacheName, manifestName))
		_, pairErr := os.Stat(filepath.Join(root, "egress.json"))
		if confErr != nil && !errors.Is(confErr, os.ErrNotExist) {
			return
		}
		if seen && sameFile(config, info) && sameFile(manifest, data) && paired == (pairErr == nil) {
			return
		}
		policyChanged := !seen || !sameFile(config, info) || paired != (pairErr == nil)
		config, manifest, paired, seen = info, data, pairErr == nil, true
		cfg, err := Read(root)
		if err != nil {
			active = Config{}
			l.current.Store(&Policy{Mode: All})
			log("event=exit_policy_invalid route=encrypted_required")
			return
		}
		active = cfg
		next = time.Time{}
		if !paired {
			l.current.Store(&Policy{Mode: All})
			return
		}
		p, err := Cached(root, cfg)
		if err != nil {
			if !policyChanged && l.Current().Mode == Selective {
				log("event=exit_geodata_invalid retained_previous=true")
				return
			}
			// A valid mode change must not leave the previous direct policy live
			// while the first selective download is in progress.
			l.current.Store(&Policy{Mode: All})
			log("event=exit_policy_waiting_for_data route=encrypted_required")
			return
		}
		l.current.Store(p)
		if release, err := Status(root); err == nil && !release.Checked.After(time.Now()) {
			next = release.Checked.Add(refreshInterval)
		}
		log("event=exit_policy_loaded mode=" + p.Mode)
	}
	load()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var updating <-chan error
		for {
			if paired && active.Mode == Selective && len(active.Rulesets) > 0 && updating == nil && !time.Now().Before(next) {
				result := make(chan error, 1)
				updating = result
				go func(c Config) {
					call, cancel := context.WithTimeout(ctx, 5*time.Minute)
					defer cancel()
					_, err := Update(call, root, c)
					result <- err
				}(active)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				load()
			case err := <-updating:
				updating = nil
				if err != nil {
					next = time.Now().Add(15 * time.Minute)
					log("event=exit_geodata_update_failed retry_minutes=15")
				} else {
					load()
				}
			}
		}
	}()
	return l
}
func sameFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime() == b.ModTime()
}
