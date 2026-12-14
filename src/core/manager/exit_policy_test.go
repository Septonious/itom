package manager

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"itom.local/core/exitpolicy"
	"itom.local/core/relay"
)

func exitSelection(t *testing.T, root, input string, ok bool) string {
	t.Helper()
	var out bytes.Buffer
	ui := New(root)
	ui.In = bufio.NewReader(strings.NewReader(input))
	ui.Out = &out
	if err := ui.exitRouting(); (err == nil) != ok {
		t.Fatalf("selection %q: %v, %s", input, err, out.String())
	}
	return out.String()
}

func TestExitMenuRoundTrip(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, exitpolicy.File)
	if err := writePrivate(path, exitpolicy.Config{Mode: exitpolicy.Direct}); err != nil {
		t.Fatal(err)
	}
	cfg, err := relay.SetAddresses(relay.Config{}, "127.0.0.1:5200", "127.0.0.1:5200")
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := relay.Export(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pairPath := filepath.Join(root, "egress.json")
	if err = writePrivate(pairPath, pairing); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(pairPath)
	if err != nil {
		t.Fatal(err)
	}
	menu := exitSelection(t, root, "\n", true)
	for _, line := range []string{"Forwarding mode: Direct", "0. Direct", "1. Selective", "2. Full", "3. Import exit JSON", "4. Show routing status"} {
		if !strings.Contains(menu, line) {
			t.Fatalf("missing %q in %s", line, menu)
		}
	}
	exitSelection(t, root, "5\n3\nsite.test\n203.0.113.0/24\n\ny\n", true)
	verify := func(mode string) {
		t.Helper()
		c, err := exitpolicy.Read(root)
		if err != nil || c.Mode != mode || strings.Join(c.Manual, ",") != "site.test,203.0.113.0/24" || len(c.Rulesets) != 0 {
			t.Fatal(err, c)
		}
		if got, err := os.ReadFile(pairPath); err != nil || !bytes.Equal(got, original) {
			t.Fatal("pairing was changed")
		}
		status := exitSelection(t, root, "4\n", true)
		if !strings.Contains(status, "Forwarding mode: "+modeName(mode)) || strings.Contains(status, pairing.Key) {
			t.Fatal("incorrect routing status")
		}
	}
	verify(exitpolicy.Direct)
	check := func(s, expected string) {
		t.Helper()
		if out := exitSelection(t, root, "6\n"+s+"\n", true); !strings.Contains(out, "decision  "+expected) {
			t.Fatal(out)
		}
	}
	exitSelection(t, root, "1\ny\n", true)
	verify(exitpolicy.Selective)
	check("blog.site.test", "exit")
	check("example.org 203.0.113.1", "exit")
	check("example.org", "direct")
	before, _ := os.ReadFile(path)
	exitSelection(t, root, "5\n3\n1.2.3.4/33\n\ny\n", false)
	exitSelection(t, root, "0\nn\n", true)
	exitSelection(t, root, "2\n\n", true)
	exitSelection(t, root, "8\n", false)
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("overwrote unchanged settings")
	}
	exitSelection(t, root, "2\ny\n", true)
	verify(exitpolicy.All)
	check("example.org", "exit")
	exitSelection(t, root, "0\ny\n", true)
	verify(exitpolicy.Direct)
	check("site.test", "direct")
	exitSelection(t, root, "1\ny\n", true)
	verify(exitpolicy.Selective)
}

func TestExitMenuUnpairedAndMissingRequired(t *testing.T) {
	root := t.TempDir()
	for _, choice := range []string{"1", "2"} {
		exitSelection(t, root, choice+"\ny\n", false)
	}
	if _, err := os.Stat(filepath.Join(root, exitpolicy.File)); !os.IsNotExist(err) {
		t.Fatal("unpaired forwarding saved")
	}
	var out bytes.Buffer
	ui := New(root)
	ui.Out = &out
	ui.In = bufio.NewReader(strings.NewReader("19\n0\ny\n0\n"))
	if err := ui.Run(); err != nil {
		t.Fatal(err)
	}
	if c, err := exitpolicy.Read(root); err != nil || c.Mode != exitpolicy.Direct {
		t.Fatal(err, c)
	}
	if err := relay.RequireConfiguredRoute(filepath.Join(root, "egress.json")); err != nil {
		t.Fatal(err)
	}
	if out := exitSelection(t, root, "4\n", false); !strings.Contains(out, "Blocked") {
		t.Fatal(out)
	}
	exitSelection(t, root, "0\ny\n", false)
}
