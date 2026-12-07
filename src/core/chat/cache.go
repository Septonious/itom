package chat

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const CacheLimit int64 = 1 << 30

var cacheMu sync.Mutex

type Cache struct {
	dir   string
	limit int64
}

func NewCache(dir string) *Cache { return &Cache{dir: dir, limit: CacheLimit} }
func (c *Cache) path(scope string, v, uid uint32) string {
	return filepath.Join(c.dir, fmt.Sprintf("%s-%08x-%08x.chat", scope, v, uid))
}
func (c *Cache) Get(scope string, v, uid uint32) []byte {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	p := c.path(scope, v, uid)
	i, e := os.Stat(p)
	if e != nil || i.Size() > 2<<20 || !i.Mode().IsRegular() {
		return nil
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return nil
	}
	now := time.Now()
	_ = os.Chtimes(p, now, now)
	return b
}
func (c *Cache) Put(scope string, v, uid uint32, b []byte) {
	if len(b) == 0 || len(b) > 2<<20 || int64(len(b)) > c.limit {
		return
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if os.MkdirAll(c.dir, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(c.dir, "pending-")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil || ce != nil {
		return
	}
	if !c.trim(c.limit - int64(len(b))) {
		return
	}
	if os.Rename(f.Name(), c.path(scope, v, uid)) != nil {
		return
	}
}
func (c *Cache) Remove(scope string, v, uid uint32) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	_ = os.Remove(c.path(scope, v, uid))
}
func (c *Cache) Reconcile(scope string, v uint32, live map[uint32]bool, identity func([]byte) string) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	entries, e := os.ReadDir(c.dir)
	if e != nil {
		return
	}
	prefix := scope + "-m-"
	var removed []string
	for _, d := range entries {
		name := d.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".chat") || d.IsDir() {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".chat"), "-")
		if len(parts) != 2 {
			continue
		}
		vv, e1 := strconv.ParseUint(parts[0], 16, 32)
		uid, e2 := strconv.ParseUint(parts[1], 16, 32)
		if e1 != nil || e2 != nil {
			continue
		}
		if uint32(vv) == v && live[uint32(uid)] {
			continue
		}
		p := filepath.Join(c.dir, name)
		if i, e := d.Info(); e == nil && i.Size() <= 2<<20 && i.Mode().IsRegular() {
			if b, e := os.ReadFile(p); e == nil {
				if id := identity(b); validID(id) {
					removed = append(removed, id)
				}
			}
		}
		_ = os.Remove(p)
	}
	for _, id := range removed {
		c.removeAttachment(scope, id, entries)
	}
}
func (c *Cache) RemoveAttachment(scope, id string) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	entries, _ := os.ReadDir(c.dir)
	c.removeAttachment(scope, id, entries)
}
func (c *Cache) removeAttachment(scope, id string, entries []os.DirEntry) {
	if !validID(id) {
		return
	}
	prefix := scope + "-a-" + id + "-"
	for _, d := range entries {
		if !d.IsDir() && strings.HasPrefix(d.Name(), prefix) && strings.HasSuffix(d.Name(), ".chat") {
			_ = os.Remove(filepath.Join(c.dir, d.Name()))
		}
	}
}
func (c *Cache) trim(target int64) bool {
	entries, e := os.ReadDir(c.dir)
	if e != nil {
		return false
	}
	type item struct {
		name string
		size int64
		time time.Time
	}
	var files []item
	var total int64
	for _, d := range entries {
		if !strings.HasSuffix(d.Name(), ".chat") || d.IsDir() {
			continue
		}
		i, e := d.Info()
		if e != nil || !i.Mode().IsRegular() {
			continue
		}
		files = append(files, item{d.Name(), i.Size(), i.ModTime()})
		total += i.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].time.Before(files[j].time) })
	for _, f := range files {
		if total <= target {
			break
		}
		if os.Remove(filepath.Join(c.dir, f.name)) == nil {
			total -= f.size
		}
	}
	return total <= target
}
