package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestManifestDeterministicAndSelfVerifying(t *testing.T) {
	seen := map[string]bool{}
	for _, profile := range []string{"home15", "home60", "mobile"} {
		for _, mode := range []string{"sync", "minus", "plus"} {
			for _, seed := range []string{"1", "2"} {
				args := []string{"-profile", profile, "-literal", mode, "-seed", seed}
				var a, b, stderr bytes.Buffer
				if run(args, &a, &stderr) != 0 || run(args, &b, &stderr) != 0 || !bytes.Equal(a.Bytes(), b.Bytes()) || stderr.Len() != 0 {
					t.Fatal(args, stderr.String())
				}
				var m manifest
				if err := json.Unmarshal(a.Bytes(), &m); err != nil {
					t.Fatal(err)
				}
				hash, err := m.Campaign.SHA256()
				if err != nil || hash != m.SHA256 || seen[hash] || m.Campaign.LiteralMode != mode {
					t.Fatal(args, hash, err)
				}
				seen[hash] = true
			}
		}
	}
	if len(seen) != 18 {
		t.Fatal(len(seen))
	}
}

func TestManifestRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"-profile", "unknown"}, 1},
		{[]string{"-literal", "unknown"}, 1},
		{[]string{"-profile", "mobile", "-store-delay", "1ms"}, 1},
		{[]string{"-store-delay", "-1ms"}, 1},
		{[]string{"-store-delay", "bad"}, 2},
		{[]string{"-seed", "bad"}, 2},
		{[]string{"-unknown"}, 2},
		{[]string{"extra"}, 2},
		{[]string{"-profile", "home15", "extra"}, 2},
	} {
		var out, stderr bytes.Buffer
		if code := run(tc.args, &out, &stderr); code != tc.code || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("%v: exit %d, stdout bytes %d, stderr %q", tc.args, code, out.Len(), stderr.String())
		}
	}
}

func TestManifestHelpAndDefaults(t *testing.T) {
	var out, stderr bytes.Buffer
	if run([]string{"-h"}, &out, &stderr) != 0 || out.Len() != 0 || !strings.Contains(stderr.String(), "profile") {
		t.Fatal("invalid help")
	}
	stderr.Reset()
	var explicit bytes.Buffer
	if run(nil, &out, &stderr) != 0 || run([]string{"-profile", "home15", "-seed", "1", "-literal", "minus", "-store-delay", "0s"}, &explicit, &stderr) != 0 || !bytes.Equal(out.Bytes(), explicit.Bytes()) {
		t.Fatal("defaults differ", stderr.String())
	}
}

type failingWriter struct{ short bool }

func (w failingWriter) Write(p []byte) (int, error) {
	if w.short {
		return len(p)/2, nil
	}
	return 0, errors.New("output unavailable")
}

func TestManifestOutputFailure(t *testing.T) {
	for _, w := range []io.Writer{failingWriter{}, failingWriter{short: true}} {
		var stderr bytes.Buffer
		if run(nil, w, &stderr) != 2 || stderr.Len() == 0 {
			t.Fatal("output failure not reported")
		}
	}
}
