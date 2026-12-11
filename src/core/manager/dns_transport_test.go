package manager

import (
	"bufio"
	"io"
	"strings"
	"testing"

	"itom.local/core/servercfg"
)

// The field grant stayed feedback-only because the manager rebuilt the DNS
// config on save and dropped the hybrid-data switch, so it never reached the
// client grant. Saving via the manager must persist hybrid data.
func TestDNSTransportSavePersistsHybridData(t *testing.T) {
	dir := t.TempDir()
	ui := New(dir)
	ui.Out = io.Discard
	ui.stoppedCheck = func() error { return nil }
	if err := servercfg.Update(ui.db(), func(c *servercfg.Config) error {
		n, e := servercfg.New("fixture")
		*c = n
		return e
	}); err != nil {
		t.Fatal(err)
	}
	ui.In = bufio.NewReader(strings.NewReader(strings.Join([]string{
		"t.example.invalid", // domain
		"127.0.0.1:53",      // listen
		"192.0.2.1",         // resolvers
		"n",                 // parallel feedback
		"y",                 // hybrid data
	}, "\n") + "\n"))
	if err := ui.dnsTransport(); err != nil {
		t.Fatal(err)
	}
	c, err := servercfg.Load(ui.db())
	if err != nil {
		t.Fatal(err)
	}
	if c.DNS == nil || !c.DNS.HybridData {
		t.Fatalf("hybrid data not persisted: %+v", c.DNS)
	}
}
