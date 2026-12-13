package tunnel

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"itom.local/core/mailbox"
	"itom.local/core/servercfg"
	"itom.local/core/wire"
)

func TestPlannerCapacityCheckedBeforeOpeningMailboxes(t *testing.T) {
	u := servercfg.User{ID: "12345678", Name: "fixture", Key: strings.Repeat("07", 32), Up: "itom-test-up", Down: "itom-test-down", Enabled: true}
	c := servercfg.Config{Schema: 1, Server: wire.ID{1}, Provider: "fixture", Users: []servercfg.User{u}}
	for i := range maxPlanAccounts + 1 {
		id := fmt.Sprintf("a%02d", i)
		c.Accounts = append(c.Accounts, servercfg.Account{ID: id, Mail: mailbox.Config{Host: "localhost", Port: 993, TLS: "tls", Username: "fixture-" + id, Password: "fixture-password"}})
	}
	if err := c.Validate(); err != nil {
		t.Fatal("fixture is not a valid stored configuration", err)
	}
	p := servercfg.Profile{Schema: 1, Kind: "itom-imap-probe", User: u, Server: c.Server, Provider: c.Provider, Accounts: c.Accounts}
	if _, _, err := profileAccounts(p, nil, nil); !errors.Is(err, servercfg.ErrConfig) {
		t.Fatal(err)
	}
	if err := Serve(t.Context(), c, t.TempDir(), func(string) {}); !errors.Is(err, servercfg.ErrConfig) {
		t.Fatal(err)
	}
	p.Accounts = p.Accounts[:maxPlanAccounts]
	if accounts, _, err := profileAccounts(p, nil, nil); err != nil || len(accounts) != maxPlanAccounts {
		t.Fatal(len(accounts), err)
	}
}
