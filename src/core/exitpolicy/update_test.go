package exitpolicy

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Tiny V2Ray records, category T, domain suffix test.com and 192.0.2.0/24.
func TestAtomicReleaseAndFailedRefresh(t *testing.T) {
	var version atomic.Int32
	var downloads atomic.Int32
	version.Store(1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := version.Load()
		sha := fmt.Sprintf("%040x", v)
		if r.URL.Path == "/ref" {
			fmt.Fprint(w, sha)
			return
		}
		file, ok := strings.CutPrefix(r.URL.Path, "/"+sha+"/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		key := "T"
		if v == 3 {
			key = "U"
		}
		data := map[string]string{
			"geosite.dat": "\x0a\x11\x0a\x01" + key + "\x12\x0c\x08\x02\x12\x08test.com",
			"geoip.dat":   "\x0a\x0d\x0a\x01T\x12\x08\x0a\x04\xc0\x00\x02\x00\x10\x18",
		}
		if name, ok := strings.CutSuffix(file, ".sha256sum"); ok {
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256([]byte(data[name])), name)
			return
		}
		downloads.Add(1)
		if file == "geosite.dat" && v == 2 {
			fmt.Fprint(w, "bad")
			return
		}
		fmt.Fprint(w, data[file])
	}))
	defer server.Close()
	s := source{server.Client(), server.URL + "/ref", server.URL + "/"}
	root := t.TempDir()
	cfg := Config{Mode: Selective, Rulesets: []string{"geoip:t", "geosite:T"}, Manual: []string{"extra.org"}}
	check := func() {
		t.Helper()
		p, e := Cached(root, cfg)
		if e != nil {
			t.Fatal(e)
		}
		if !p.Forward("sub.test.com", netip.Addr{}) || !p.Forward("extra.org", netip.Addr{}) || !p.Forward("", netip.MustParseAddr("192.0.2.95")) || p.Forward("nottest.com", netip.MustParseAddr("192.0.3.1")) {
			t.Fatal("incorrect union")
		}
	}
	for _, v := range []int32{1, 1, 2, 3, 4} {
		version.Store(v)
		_, err := s.refresh(t.Context(), root, cfg)
		if (err != nil) != (v == 2 || v == 3) {
			t.Fatalf("v%d: %v", v, err)
		}
		r, e := Status(root)
		if e != nil || v < 4 && r.SHA != fmt.Sprintf("%040x", 1) || v == 4 && r.SHA != fmt.Sprintf("%040x", 4) {
			t.Fatalf("v%d changed live release %v", v, e)
		}
		if v == 1 && downloads.Load() != 2 {
			t.Fatal("downloaded unchanged generation")
		}
		check()
	}
	r, _ := Status(root)
	if err := os.WriteFile(filepath.Join(root, cacheName, r.Folder, "geoip.dat"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := Cached(root, cfg); e == nil {
		t.Fatal("corrupt cached file accepted")
	}
	if _, e := s.refresh(t.Context(), root, cfg); e != nil {
		t.Fatal(e)
	}
	check()
	if refreshInterval != 24*time.Hour {
		t.Fatal("wrong refresh interval")
	}
}

func TestManualList(t *testing.T) {
	c := Config{Mode: Selective, Manual: []string{"192.0.2.1", "198.51.100.0/24", "2001:db8::/32", "domain:site.test", "full:exact.test", "bücher.example"}}
	p, e := Cached(t.TempDir(), c)
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"a.site.TEST.", "exact.test", "xn--bcher-kva.example"} {
		if !p.Forward(name, netip.Addr{}) {
			t.Fatal(name)
		}
	}
	for _, addr := range []string{"192.0.2.1", "198.51.100.76", "2001:db8::2"} {
		if !p.Forward("", netip.MustParseAddr(addr)) {
			t.Fatal(addr)
		}
	}
	if p.Forward("x.exact.test", netip.MustParseAddr("192.0.2.2")) || p.Forward("offsite.test", netip.Addr{}) {
		t.Fatal("false match")
	}
	for _, line := range []string{"# blank", "geoip:ru", "geosite:test", "111.333.444.555", "1.2.3.4/35", "fe80::1%lo", "https://something"} {
		if _, e := (Config{Mode: Selective, Manual: []string{line}}).compile(""); e == nil {
			t.Errorf("accepted %q", line)
		}
	}
}

func TestWatchModeTransitions(t *testing.T) {
	root := t.TempDir()
	write := func(file, value string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(root, file), []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("egress.json", "{}")
	write(File, `{"mode":"direct"}`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	l := Watch(ctx, root, nil)
	if l.Current().Mode != Direct {
		t.Fatal("direct start")
	}
	for _, c := range []Config{{Mode: Selective, Manual: []string{"test.org"}}, {Mode: "malformed"}} {
		raw, _ := json.Marshal(c)
		write(File, string(raw))
		want := c.Mode
		if want == "malformed" {
			want = All
		}
		until := time.Now().Add(4 * time.Second)
		for time.Now().Before(until) && l.Current().Mode != want {
			time.Sleep(10 * time.Millisecond)
		}
		if got := l.Current().Mode; got != want {
			t.Fatalf("wanted %s, have %s", want, got)
		}
	}
}
