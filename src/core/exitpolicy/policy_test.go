package exitpolicy

import (
	"net/netip"
	"os"
	"testing"
)

func TestReleasePreset(t *testing.T) {
	dir := os.Getenv("ITOM_EXIT_GEO_TEST")
	if dir == "" {
		t.Skip("requires matched release data")
	}
	p, e := Default().compile(dir)
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"t.me", "web.telegram.org", "instagram.com", "whatsapp.com", "facebook.com", "chatgpt.com", "claude.ai", "gemini.google.com", "deepseek.com"} {
		if !p.Forward(name, netip.Addr{}) {
			t.Errorf("%s not matched", name)
		}
	}
	if p.Forward("example.org", netip.Addr{}) {
		t.Fatal("unrelated name selected")
	}
}
