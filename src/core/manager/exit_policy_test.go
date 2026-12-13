package manager

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"itom.local/core/exitpolicy"
)

func TestExitMenuRoundTrip(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, exitpolicy.File)
	if err := writePrivate(path, exitpolicy.Config{Mode: exitpolicy.Direct}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	command := func(input string, ok bool) {
		t.Helper()
		out.Reset()
		u := &UI{State: root, In: bufio.NewReader(strings.NewReader(input)), Out: &out}
		if err := u.exitRouting(); (err == nil) != ok {
			t.Fatalf("%v %s", err, out.String())
		}
	}
	command("5\nsite.test\n203.0.113.0/24\n\ny\n", true)
	for _, s := range []string{"blog.site.test", "example.org 203.0.113.1"} {
		command("11\n"+s+"\n", true)
		if !strings.Contains(out.String(), "decision  exit") {
			t.Fatal(out.String())
		}
	}
	before, _ := os.ReadFile(path)
	command("5\n1.2.3.4/33\n\ny\n", false)
	command("8\nn\n", true)
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("overwrote unchanged settings")
	}
	command("8\ny\n", true)
	command("11\nsite.test\n", true)
	if !strings.Contains(out.String(), "decision  direct") {
		t.Fatal(out.String())
	}
	command("9\ny\n", true)
	c, e := exitpolicy.Read(root)
	if e != nil || c.Mode != exitpolicy.Selective || len(c.Manual) != 2 {
		t.Fatal(e, c)
	}
}
