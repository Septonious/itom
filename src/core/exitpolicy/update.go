package exitpolicy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	refreshInterval = 24 * time.Hour
	cacheName       = "exit-geo"
	manifestName    = "current.json"
	maxFile         = 160 << 20
)

type Release struct {
	SHA     string            `json:"sha"`
	Checked time.Time         `json:"checked"`
	Folder  string            `json:"folder"`
	Hashes  map[string]string `json:"hashes"`
}

func hexID(s string, size int) bool {
	_, err := hex.DecodeString(s)
	return len(s) == size && err == nil
}

func generation(name string) bool {
	suffix, ok := strings.CutPrefix(name, "release-")
	return ok && len(suffix) > 0 && len(suffix) <= 10 && strings.Trim(suffix, "0123456789") == ""
}

func Status(root string) (Release, error) {
	var r Release
	data, err := os.ReadFile(filepath.Join(root, cacheName, manifestName))
	if err != nil {
		return r, err
	}
	if json.Unmarshal(data, &r) != nil || !hexID(r.SHA, 40) || !generation(r.Folder) {
		return r, errors.New("invalid exit GeoData manifest")
	}
	return r, nil
}

var datasets = []string{"geoip.dat", "geosite.dat"}

func (r Release) load(root string, c Config) (*Policy, error) {
	dir := filepath.Join(root, cacheName, r.Folder)
	for _, file := range datasets {
		f, err := os.Open(filepath.Join(dir, file))
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(f, maxFile+1))
		f.Close()
		if err != nil || n == 0 || n > maxFile || hex.EncodeToString(h.Sum(nil)) != r.Hashes[file] {
			return nil, errors.New("exit GeoData checksum mismatch")
		}
	}
	return c.compile(dir)
}

type source struct {
	client   *http.Client
	ref, raw string
}

var upstream = source{
	&http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	"https://api.github.com/repos/runetfreedom/russia-v2ray-rules-dat/commits/release",
	"https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/",
}

func (s source) fetch(ctx context.Context, url string, limit int64, to io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ITOM-GeoData")
	if url == s.ref {
		req.Header.Set("Accept", "application/vnd.github.sha")
	}
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("GeoData upstream HTTP %d", res.StatusCode)
	}
	n, err := io.Copy(to, io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if n == 0 || n > limit {
		return errors.New("invalid GeoData response length")
	}
	return nil
}

func (s source) download(ctx context.Context, dir string, r *Release, name string) error {
	url := s.raw + r.SHA + "/" + name
	var b bytes.Buffer
	if err := s.fetch(ctx, url+".sha256sum", 512, &b); err != nil {
		return err
	}
	fields := strings.Fields(b.String())
	if len(fields) != 2 || fields[1] != name || !hexID(fields[0], 64) {
		return errors.New("invalid dataset checksum record")
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	err = s.fetch(ctx, url, maxFile, io.MultiWriter(f, h))
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if sum != strings.ToLower(fields[0]) {
		return fmt.Errorf("checksum mismatch for %s", name)
	}
	r.Hashes[name] = sum
	return nil
}

func persist(dir string, r Release) error {
	f, err := os.CreateTemp(dir, ".manifest-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = errors.Join(json.NewEncoder(f).Encode(r), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, manifestName))
}

// Both files use the same immutable release. Confirm all configured
// categories before committing the one shared cache pointer.
func (s source) refresh(ctx context.Context, root string, c Config) (*Policy, error) {
	var b bytes.Buffer
	if err := s.fetch(ctx, s.ref, 4<<20, &b); err != nil {
		return nil, err
	}
	sha := strings.TrimSpace(b.String())
	if !hexID(sha, 40) {
		var obj struct{ SHA string }
		if json.Unmarshal(b.Bytes(), &obj) != nil || !hexID(obj.SHA, 40) {
			return nil, errors.New("invalid GeoData release")
		}
		sha = obj.SHA
	}
	parent := filepath.Join(root, cacheName)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, err
	}
	old, err := Status(root)
	if err == nil && old.SHA == sha {
		if p, err := old.load(root, c); err == nil {
			old.Checked = time.Now().UTC()
			return p, persist(parent, old)
		}
	}
	dir, err := os.MkdirTemp(parent, "release-*")
	if err != nil {
		return nil, err
	}
	published := false
	defer func() {
		if !published {
			os.RemoveAll(dir)
		}
	}()
	r := Release{SHA: sha, Folder: filepath.Base(dir), Hashes: map[string]string{}}
	for _, name := range datasets {
		if err = s.download(ctx, dir, &r, name); err != nil {
			return nil, err
		}
	}
	p, err := c.compile(dir)
	if err != nil {
		return nil, err
	}
	r.Checked = time.Now().UTC()
	if err = persist(parent, r); err != nil {
		return nil, err
	}
	published = true
	// Retire only directories created by this cache. Keep one previous
	// generation for readers that observed the old manifest during reload.
	entries, _ := os.ReadDir(parent)
	for _, e := range entries {
		if !e.IsDir() || !generation(e.Name()) || e.Name() == r.Folder || e.Name() == old.Folder {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 2*refreshInterval {
			os.RemoveAll(filepath.Join(parent, e.Name()))
		}
	}
	return p, nil
}
